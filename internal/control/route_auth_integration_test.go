package control

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"shipyard/internal/model"
	"shipyard/internal/proxy"
)

func TestDockerRouteAuth(t *testing.T) {
	if os.Getenv("SHIPYARD_PROXY_DOCKER_TEST") != "1" {
		t.Skip("requires an isolated local Docker container using the managed HAProxy image")
	}
	const ops = "c1c6965c-a331-4928-bc7f-4df95d23ab38"
	const reports = "ab035b6f-21ed-4fd1-91b8-a8bc31fbf6b7"
	hashes := map[string]map[string]string{}
	for profile, password := range map[string]string{ops: "ops-fixture", reports: "reports-fixture"} {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), model.AuthPasswordCost)
		if err != nil {
			t.Fatal(err)
		}
		hashes[profile] = map[string]string{"tester": string(hash)}
	}
	cert, ca := certificate(t)
	bindings := []proxy.Binding{
		{
			ID: "protected", Certificate: true, AuthProfiles: hashes,
			Targets: []model.Target{{Address: "127.0.0.1", Port: 8080}},
			Route: model.Route{Domain: "api.example.com", Protocol: "https", TLS: "terminate",
				AuthRules: []model.RouteAuthRule{
					{Path: `^/admin/reports$`, Match: "regex", ProfileID: reports},
					{Path: "/admin", Match: "subtree", ProfileID: ops},
				},
				RateLimits: []model.RateLimit{{Path: "/admin/limited", Match: "exact", Requests: 1, WindowSeconds: 30}},
			},
		},
		{
			ID: "second", Certificate: true, AuthProfiles: hashes,
			Targets: []model.Target{{Address: "127.0.0.1", Port: 8080}},
			Route: model.Route{Domain: "second.example.com", Protocol: "https", TLS: "terminate",
				AuthRules: []model.RouteAuthRule{{Path: "/private", Match: "exact", ProfileID: ops}},
			},
		},
	}
	config, err := proxy.Render(bindings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(config, "userlist auth_"+ops) != 1 {
		t.Fatal("a shared profile should render one userlist")
	}
	config += "\nfrontend fixture\n  mode http\n  bind 127.0.0.1:8080\n  http-request return status 200 content-type text/plain lf-string %[req.hdr(Authorization)]\n"
	assets, err := proxy.RoutingAssets(bindings, proxy.Options{})
	if err != nil {
		t.Fatal(err)
	}
	assets["haproxy.cfg"] = []byte(config)
	root := t.TempDir()
	for _, folder := range []string{"maps", "certs", "errors"} {
		if err = os.Mkdir(filepath.Join(root, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for line := range strings.SplitSeq(config, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "errorfile" {
			response := fmt.Sprintf("HTTP/1.1 %s Fixture Error\r\nContent-Length: 0\r\n\r\n", fields[1])
			if err = os.WriteFile(filepath.Join(root, "errors", fields[1]+".http"), []byte(response), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for file, data := range assets {
		path := filepath.Join(root, "maps", file)
		if file == "haproxy.cfg" {
			path = filepath.Join(root, file)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(root, "certs", "fixture.pem"), cert, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v\n%s", args[0], err, out)
		}
		return strings.TrimSpace(string(out))
	}
	mount := root + ":/usr/local/etc/haproxy:ro"
	docker("run", "--pull=never", "--rm", "-v", mount, proxy.Image, "haproxy", "-c", "-f", "/usr/local/etc/haproxy/haproxy.cfg")
	id := docker("run", "--pull=never", "-d", "-p", "127.0.0.1::443", "--tmpfs", "/var/lib/haproxy:mode=0777", "-v", mount, proxy.Image)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", id).Run() })
	address := docker("port", id, "443/tcp")
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: ca, MinVersion: tls.VersionTLS13},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	ready := false
	for i := 0; i < 30; i++ {
		res, err := client.Get("https://api.example.com/public")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("proxy did not start:\n%s", docker("logs", id))
	}
	for _, test := range []struct {
		host, path, password string
		status               int
	}{
		{"api", "/admin/reports", "", 401},
		{"api", "/admin/reports", "ops-fixture", 401},
		{"api", "/admin/reports/", "ops-fixture", 401},
		{"api", "/admin/reports?view=weekly", "reports-fixture", 200},
		{"api", "/admin/settings", "ops-fixture", 200},
		{"api", "/ad%6din/settings", "", 401},
		{"api", "/ADMIN/settings", "", 401},
		{"api", "/admin//settings", "", 400},
		{"api", "/public", "", 200},
		{"second", "/admin/reports", "", 200},
		{"second", "/private", "ops-fixture", 200},
		{"second", "/private/", "", 401},
		{"api", "/admin/limited", "ops-fixture", 200},
		{"api", "/admin/limited", "ops-fixture", 429},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+test.host+".example.com"+test.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if test.password != "" {
			req.SetBasicAuth("tester", test.password)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v\n%s", test.path, err, docker("logs", id))
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != test.status {
			t.Fatalf("%s: %d want %d (%v)", test.path, res.StatusCode, test.status, err)
		}
		if res.StatusCode == 401 && !strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Fatal("missing Basic Auth challenge")
		}
		if res.StatusCode == 200 && len(body) != 0 {
			t.Fatal("proxy forwarded the Basic Auth header")
		}
	}
}
