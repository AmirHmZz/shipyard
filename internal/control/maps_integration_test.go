package control

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"shipyard/internal/deploy"
	"shipyard/internal/model"
	"shipyard/internal/proxy"
	"shipyard/internal/remote"
)

func TestLinuxHostnameMapsAndRecovery(t *testing.T) {
	if os.Getenv("SHIPYARD_INTEGRATION") != "1" || os.Getenv("SHIPYARD_FIXTURE_HOST") == "" {
		t.Skip("requires an isolated prepared SSH fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	host := os.Getenv("SHIPYARD_FIXTURE_HOST")
	key, err := os.ReadFile(os.Getenv("SHIPYARD_FIXTURE_PRIVATE_KEY_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := remote.Fingerprint(ctx, host, 2222)
	if err != nil {
		t.Fatal(err)
	}
	client, err := remote.Dial(ctx, model.Server{Host: host, Port: 2222, User: "root", Fingerprint: fingerprint}, string(key), "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	file := filepath.Join(t.TempDir(), "backend")
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", file, "../../tests/fixture")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	binary, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	root := remote.Root + "/map-fixture"
	if err = client.Run(ctx, remote.Command("mkdir", "-p", root), nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err = deploy.Write(ctx, client, root+"/backend", binary); err != nil {
		t.Fatal(err)
	}
	if err = client.Run(ctx, remote.Command("chmod", "755", root+"/backend"), nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	bindings := []proxy.Binding{}
	if _, err = deploy.Output(ctx, client, "docker", "network", "create", "shipyard-map-test"); err != nil {
		t.Fatal(err)
	}
	defer client.Run(context.WithoutCancel(ctx), remote.Command("docker", "network", "rm", "shipyard-map-test"), nil, io.Discard)
	cert, pool := certificate(t)
	certs := map[string][]byte{}
	for i, kind := range []string{"wild", "specific", "exact"} {
		name := "shipyard-map-" + kind
		if err = client.Run(ctx, remote.Command("docker", "run", "-d", "--name", name, "--entrypoint", "/fixture/backend", "-e", "VERSION="+kind, "-v", root+":/fixture:ro", "--network", "shipyard-map-test", proxy.Image), nil, io.Discard); err != nil {
			t.Fatal(err)
		}
		defer client.Run(context.WithoutCancel(ctx), remote.Command("docker", "rm", "-f", name), nil, io.Discard)
		address, err := deploy.Output(ctx, client, "docker", "inspect", "--format", "{{(index .NetworkSettings.Networks \"shipyard-map-test\").IPAddress}}", name)
		if err != nil {
			t.Fatal(err)
		}
		certs[kind] = cert
		bindings = append(bindings, proxy.Binding{ID: kind, Certificate: true, Route: model.Route{Protocol: "https", TLS: "terminate", Domain: []string{"*.example.com", "*.sub.example.com", "api.example.com"}[i]}, Targets: []model.Target{{Address: address, Port: 8080}}})
	}
	bindings[2].Route.RateLimits = []model.RateLimit{
		{Path: "/limited", Match: "subtree", Requests: 2, WindowSeconds: 60},
		{Path: "/limited/login", Match: "subtree", Requests: 1, WindowSeconds: 60},
		{Path: "/limited/login", Match: "exact", Requests: 1, WindowSeconds: 60},
		{Path: "/recover", Match: "exact", Requests: 1, WindowSeconds: 2},
		{Path: "/after-failure", Match: "exact", Requests: 1, WindowSeconds: 60},
	}
	const offlineHost = "offline.example.net"
	bindings = append(bindings, proxy.Binding{ID: "offline", Certificate: true, Route: model.Route{Protocol: "https", TLS: "terminate", Domain: offlineHost}})
	offlineBundle, offlinePool := certificate(t, offlineHost)
	certs["offline"] = offlineBundle
	config, err := proxy.Render(bindings, proxy.Options{IPv6: true})
	if err != nil {
		t.Fatal(err)
	}
	maps, err := proxy.RoutingMaps(bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err = proxy.Apply(ctx, client, config, certs, io.Discard, maps); err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "app.example.com", MinVersion: tls.VersionTLS12}}}
	check := func(hostname, expected string) {
		t.Helper()
		for attempt := 0; attempt < 30; attempt++ {
			req, _ := http.NewRequestWithContext(ctx, "GET", "https://"+net.JoinHostPort(host, "443")+"/api/unchanged?flag=yes", nil)
			req.Host = hostname
			res, err := httpClient.Do(req)
			if err == nil {
				body, _ := io.ReadAll(res.Body)
				res.Body.Close()
				if expected == "" && res.StatusCode == 404 && strings.Contains(string(body), "Site not found") {
					return
				}
				var upstream map[string]string
				_ = json.Unmarshal(body, &upstream)
				if expected != "" && upstream["version"] == expected && upstream["path"] == "/api/unchanged" {
					return
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatal("unexpected hostname mapping", hostname, expected)
	}
	t.Run("hostname maps and recovery", func(t *testing.T) {
		check("API.EXAMPLE.COM.:80", "exact")
		check("www.example.com", "wild")
		check("a.sub.example.com", "specific")
		check("example.com", "")
		check("badexample.com", "")
		check("unknown.test", "")
		request, _ := http.NewRequestWithContext(ctx, "GET", "https://"+net.JoinHostPort(host, "443")+"/", nil)
		request.Host = offlineHost
		offlineTLS := httpClient.Transport.(*http.Transport).Clone()
		offlineTLS.TLSClientConfig.RootCAs = offlinePool
		offlineTLS.TLSClientConfig.ServerName = offlineHost
		defer offlineTLS.CloseIdleConnections()
		response, err := (&http.Client{Timeout: httpClient.Timeout, Transport: offlineTLS}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != 503 || !strings.Contains(string(body), "Service unavailable") || response.Header.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Fatal("unavailable route did not retain HTTPS and serve the custom 503 page", response.Status, string(body))
		}
		unknownSNI := httpClient.Transport.(*http.Transport).Clone()
		unknownSNI.TLSClientConfig.ServerName = "unknown.test"
		unknownSNI.TLSClientConfig.InsecureSkipVerify = true // Check server-side rejection independent of client validation.
		defer unknownSNI.CloseIdleConnections()
		if res, err := (&http.Client{Timeout: httpClient.Timeout, Transport: unknownSNI}).Do(request); err == nil {
			res.Body.Close()
			t.Fatal("unmatched SNI negotiated TLS with a fallback certificate")
		}
		rateStatus := func(c *http.Client, hostname, path string, want int) bool {
			t.Helper()
			req, err := http.NewRequestWithContext(ctx, "GET", "https://"+net.JoinHostPort(host, "443")+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = hostname
			req.Header.Set("X-Forwarded-For", "198.51.100.10")
			if strings.Contains(path, "?") {
				req.Header.Set("X-Forwarded-For", "198.51.100.11")
			}
			reused := false
			req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
				GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused },
			}))
			res, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != want {
				t.Fatalf("%s%s: got HTTP %d, want %d", hostname, path, res.StatusCode, want)
			}
			return reused
		}
		rateStatus(httpClient, "api.example.com", "/limited/login", 200)
		if !rateStatus(httpClient, "api.example.com", "/limited/login/child", 200) {
			t.Fatal("expected the two path rules to be exercised on a reused connection")
		}
		for _, check := range []struct {
			path string
			want int
		}{
			{"/limited/login?spoof=1", 429},
			{"/limited/login/other", 429},
			{"/limited", 200},
			{"/limited/other", 200},
			{"/limited/another", 429},
			{"/limited-more", 200},
			{"/%6cimited", 200},
			{"/recover", 200},
			{"/recover", 429},
		} {
			rateStatus(httpClient, "api.example.com", check.path, check.want)
		}
		rateStatus(httpClient, "www.example.com", "/limited/login", 200)
		v6Transport := httpClient.Transport.(*http.Transport).Clone()
		v6Transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return client.DialContext(ctx, "tcp", "[::1]:443")
		}
		defer v6Transport.CloseIdleConnections()
		v6Client := &http.Client{Timeout: httpClient.Timeout, Transport: v6Transport}
		rateStatus(v6Client, "api.example.com", "/limited/login", 200)
		rateStatus(v6Client, "api.example.com", "/limited/login", 429)
		time.Sleep(4 * time.Second)
		rateStatus(httpClient, "api.example.com", "/recover", 200)
		bad := map[string][]byte{"hosts.map": maps["hosts.map"], "wildcards.map": []byte("[( b_wild\n"), "redirects.map": maps["redirects.map"]}
		if err = proxy.Apply(ctx, client, config, certs, io.Discard, bad); err == nil {
			t.Fatal("invalid map regex accepted")
		}
		check("api.example.com", "exact")
		if err = client.Run(ctx, "cd /var/lib/shipyard/proxy && cp haproxy.cfg previous.cfg && rm -rf previous-certs previous-maps previous-errors && cp -a certs previous-certs && cp -a maps previous-maps && cp -a errors previous-errors && echo existing > pending", nil, io.Discard); err != nil {
			t.Fatal(err)
		}
		if err = deploy.Write(ctx, client, remote.Root+"/proxy/maps/wildcards.map", []byte("[( b_bad\n")); err != nil {
			t.Fatal(err)
		}
		if err = proxy.Apply(ctx, client, config, certs, io.Discard, maps); err != nil {
			t.Fatal("interrupted maps recovery", err)
		}
		check("a.sub.example.com", "specific")
		badConfig, err := proxy.Render(bindings, proxy.Options{Bindings: proxy.Bindings{"web": {"203.0.113.254"}}})
		if err != nil {
			t.Fatal(err)
		}
		if err = proxy.Apply(ctx, client, badConfig, certs, io.Discard, maps); err == nil {
			t.Fatal("unassigned bind accepted")
		}
		check("api.example.com", "exact")
		check("a.sub.example.com", "specific")
		rateStatus(httpClient, "api.example.com", "/after-failure", 200)
		rateStatus(httpClient, "api.example.com", "/after-failure", 429)
		t.Log("hostname normalization, exact/wildcard precedence, unchanged paths, invalid maps, interruption and bind recovery passed")
	})
	t.Run("per-address ingress", func(t *testing.T) {
		const first, second = "127.0.0.1", "127.0.0.2"
		bindings[0].Address, bindings[1].Address = second, second
		bindings[2].Address, bindings[3].Address = first, first
		rpcTarget := model.Target{Address: bindings[2].Targets[0].Address, Port: 9090}
		bindings = append(bindings, proxy.Binding{ID: "rpc", Address: first, Certificate: true,
			Route: model.Route{Domain: "grpc.example.com", Protocol: "grpc", TLS: "terminate"}, Targets: []model.Target{rpcTarget}})
		certs["rpc"] = cert
		for i, address := range []string{first, second} {
			id := []string{"tcpfirst", "tcpsecond"}[i]
			certs[id] = cert
			bindings = append(bindings, proxy.Binding{ID: id, Address: address, Certificate: true,
				Route:   model.Route{Domain: "tcp.example.com", Protocol: "tcp", TLS: "terminate", ListenPort: 15432},
				Targets: []model.Target{{Address: bindings[i].Targets[0].Address, Port: 7000}}})
		}
		opts := proxy.Options{WebAddresses: []string{first, second}}
		config, err := proxy.Render(bindings, opts)
		if err != nil {
			t.Fatal(err)
		}
		assets, err := proxy.RoutingAssets(bindings, opts)
		if err != nil {
			t.Fatal(err)
		}
		rejected := errors.New("fixture rejected live candidate")
		if err = proxy.ApplyVerified(ctx, client, config, certs, io.Discard, assets, func() error { return rejected }); !errors.Is(err, rejected) {
			t.Fatalf("candidate verification returned %v", err)
		}
		httpClient.CloseIdleConnections()
		check("api.example.com", "exact")
		if err = proxy.Apply(ctx, client, config, certs, io.Discard, assets); err != nil {
			t.Fatal(err)
		}
		probe := func(address, hostname string, secure bool, want int) {
			t.Helper()
			port, scheme := "80", "http"
			if secure {
				port, scheme = "443", "https"
			}
			tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: hostname, MinVersion: tls.VersionTLS12},
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return client.DialContext(ctx, "tcp", net.JoinHostPort(address, port))
				}}
			defer tr.CloseIdleConnections()
			h := &http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res, err := h.Get(scheme + "://" + hostname)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != want {
				t.Fatalf("%s on %s returned %d, want %d", hostname, address, res.StatusCode, want)
			}
		}
		probe(first, "api.example.com", true, 200)
		probe(first, "api.example.com", false, 308)
		probe(second, "api.example.com", true, 404)
		probe(second, "api.example.com", false, 404)
		probe(second, "a.sub.example.com", true, 200)
		probe(first, "a.sub.example.com", false, 404)
		rpc, err := grpc.NewClient("passthrough:///grpc.example.com:443",
			grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{ServerName: "grpc.example.com", RootCAs: pool, MinVersion: tls.VersionTLS12})),
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				return client.DialContext(ctx, "tcp", first+":443")
			}))
		if err != nil {
			t.Fatal(err)
		}
		defer rpc.Close()
		rpcCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if _, err = healthpb.NewHealthClient(rpc).Check(rpcCtx, &healthpb.HealthCheckRequest{Service: "fixture"}); err != nil {
			t.Fatal(err)
		}
		for _, address := range []string{first, second} {
			raw, err := client.DialContext(ctx, "tcp", address+":15432")
			if err != nil {
				t.Fatal(err)
			}
			conn := tls.Client(raw, &tls.Config{ServerName: "tcp.example.com", RootCAs: pool, MinVersion: tls.VersionTLS12})
			defer conn.Close()
			if _, err = io.WriteString(conn, "test\n"); err != nil {
				t.Fatal(err)
			}
			if reply, err := bufio.NewReader(conn).ReadString('\n'); err != nil || reply != "echo:test\n" {
				t.Fatalf("TCP on %s returned %q, %v", address, reply, err)
			}
		}
	})
}
