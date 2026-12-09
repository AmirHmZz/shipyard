package proxy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"shipyard/internal/model"
	"strings"
	"testing"
)

func TestChallengeRuleOrdering(t *testing.T) {
	for _, address := range []string{"", "192.0.2.1"} {
		for _, challengeAddress := range []string{address, "192.0.2.10"} {
			t.Run(fmt.Sprintf("listener=%s/challenge=%s", address, challengeAddress), func(t *testing.T) {
				opts := Options{Challenge: &Challenge{Domains: []string{"shipyard.example.com"}, Address: challengeAddress, Target: model.Target{Address: "127.0.0.1", Port: 8080}}}
				if address != "" {
					opts.WebAddresses = []string{address}
				}
				config, err := Render(nil, opts)
				if err != nil {
					t.Fatal(err)
				}
				frontend := strings.SplitN(strings.SplitN(config, "frontend ", 2)[1], "\nbackend ", 2)[0]
				switchAt := strings.Index(frontend, "  use_backend ")
				if switchAt < 0 || strings.Contains(frontend[switchAt:], "  http-request ") {
					t.Fatal("request processing appears after backend selection", frontend)
				}
				acme := strings.Index(frontend, "  use_backend shipyard_acme ")
				wantACME := address == "" || address == challengeAddress
				if (acme >= 0) != wantACME || wantACME && acme > strings.Index(frontend, "  use_backend %[var(txn.shipyard_backend)]") {
					t.Fatal("ACME listener isolation or routing precedence changed", frontend)
				}
				if os.Getenv("SHIPYARD_PROXY_CONFIG_TEST") != "1" {
					return
				}
				// Opt-in validation against the real image; warnings are fatal.
				root := t.TempDir()
				for _, dir := range []string{"maps", "errors"} {
					if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
						t.Fatal(err)
					}
				}
				write := func(name string, data []byte) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				write("haproxy.cfg", []byte(config))
				maps, err := RoutingAssets(nil, opts)
				if err != nil {
					t.Fatal(err)
				}
				for name, data := range maps {
					write(filepath.Join("maps", name), data)
				}
				for _, page := range errorPages {
					data, err := renderErrorResponse(page)
					if err != nil {
						t.Fatal(err)
					}
					write(fmt.Sprintf("errors/%d.http", page.Code), data)
				}
				run := func(args ...string) string {
					t.Helper()
					out, err := exec.Command("docker", args...).CombinedOutput()
					if err != nil {
						t.Fatalf("docker %v: %v\n%s", args, err, out)
					}
					return strings.TrimSpace(string(out))
				}
				id := run("create", "--user", "0", Image, "haproxy", "-c", "-dW", "-f", "/usr/local/etc/haproxy/haproxy.cfg")
				t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
				run("cp", root+"/.", id+":/usr/local/etc/haproxy/")
				t.Log(run("start", "-a", id))
				if code := run("inspect", "-f", "{{.State.ExitCode}}", id); code != "0" {
					t.Fatalf("HAProxy validation exited %s", code)
				}
			})
		}
	}
}

func TestDashboardChallengeAndReservedHost(t *testing.T) {
	target := model.Target{Address: "172.24.0.2", Port: 8080}
	bindings := []Binding{{ID: "wild", Route: model.Route{Protocol: "https", TLS: "terminate", Domain: "*.example.com"}, Targets: []model.Target{target}}, {ID: "dashboard", Route: model.Route{Protocol: "https", TLS: "terminate", Domain: "shipyard.example.com"}, Targets: []model.Target{target}, Unavailable: true}}
	maps, e := RoutingMaps(bindings)
	if e != nil || !strings.Contains(string(maps["hosts.map"]), "shipyard.example.com unavailable") {
		t.Fatal(maps, e)
	}
	cfg, e := Render(bindings, Options{Challenge: &Challenge{Domains: []string{"shipyard.example.com"}, Target: target}})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(cfg, "bind 127.0.0.1:8080") || !strings.Contains(cfg, "backend shipyard_acme") || !strings.Contains(cfg, "X-Forwarded-Proto http") || strings.Contains(cfg, "backend b_dashboard") {
		t.Fatal(cfg)
	}
	cfg, e = Render(bindings)
	if e != nil || strings.Contains(cfg, "shipyard_setup") {
		t.Fatal("bootstrap was not removed", e)
	}
	for _, domain := range []string{"*.example.com", "invalid domain", "host:80"} {
		if _, e = Render(bindings, Options{Challenge: &Challenge{Domains: []string{domain}, Target: target}}); e == nil {
			t.Fatal("invalid challenge hostname", domain)
		}
	}
}
