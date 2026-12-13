package deploy

import (
	"context"
	"encoding/json"
	"io"
	"reflect"
	"shipyard/internal/model"
	"strings"
	"testing"
)

type serviceJobExecutor struct {
	replicas string
}

func (n serviceJobExecutor) Close() error { return nil }

func (n serviceJobExecutor) RunSeparated(ctx context.Context, command string, in io.Reader, out, _ io.Writer) error {
	return n.Run(ctx, command, in, out)
}

func (n serviceJobExecutor) Run(_ context.Context, command string, _ io.Reader, out io.Writer) error {
	switch {
	case strings.Contains(command, "'ps'"):
		_, err := io.WriteString(out, "replica-1\nreplica-2\n")
		return err
	case strings.Contains(command, "'inspect'"):
		_, err := io.WriteString(out, n.replicas)
		return err
	default:
		return nil
	}
}

func TestServiceJobUsesPinnedImageAndExistingNetworksAndMounts(t *testing.T) {
	const compose = `{"services":{"api":{"image":"registry/app:moving","scale":2,"environment":{"TOKEN":"a$b"},"networks":{"private":{"ipv4_address":"10.0.0.4","aliases":["api"]}},"volumes":[{"type":"volume","source":"data","target":"/data","read_only":true}],"ports":["80:80"]},"db":{"image":"unused"}},"networks":{"private":{"name":"sy-a_private"},"unused":{"name":"unused"}},"volumes":{"data":{"name":"sy-a_data"}}}`
	var cfg map[string]any
	if err := json.Unmarshal([]byte(compose), &cfg); err != nil {
		t.Fatal(err)
	}
	r := model.Release{ID: "release", AppID: "a", App: model.App{Engine: "compose"}, Images: map[string]string{"api": "sha256:pinned"}}
	engine := Engine{Remote: serviceJobExecutor{replicas: `[{"Mounts":[]},{"Mounts":[]}]`}}
	name, service, err := engine.serviceJobCompose(context.Background(), r,
		model.JobRun{Command: []string{"refresh", "$TOKEN"}}, model.JobAttempt{Container: "job-1"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if name != "job-1" || len(cfg["services"].(map[string]any)) != 1 ||
		service["image"] != "sha256:pinned" || service["ports"] != nil || service["scale"] != nil {
		t.Fatal(cfg)
	}
	wantNetworks := map[string]any{"private": map[string]any{"name": "sy-a_private", "external": true}}
	if !reflect.DeepEqual(cfg["networks"], wantNetworks) ||
		!reflect.DeepEqual(service["networks"], map[string]any{"private": nil}) ||
		cfg["volumes"].(map[string]any)["data"].(map[string]any)["name"] != "sy-a_data" {
		t.Fatal(cfg)
	}
	escapeJobComposeValues(cfg)
	if !reflect.DeepEqual(service["entrypoint"], []string{"refresh"}) ||
		!reflect.DeepEqual(service["command"], []string{"$$TOKEN"}) ||
		service["environment"].(map[string]any)["TOKEN"] != "a$$b" {
		t.Fatal(service)
	}
}

func TestServiceJobRejectsDifferentReplicaVolumes(t *testing.T) {
	engine := Engine{Remote: serviceJobExecutor{replicas: `[{"Mounts":[{"Type":"volume","Name":"replica-1","Destination":"/cache"}]},{"Mounts":[{"Type":"volume","Name":"replica-2","Destination":"/cache"}]}]`}}
	err := engine.configureServiceJobMounts(context.Background(), model.Release{}, "api", map[string]any{}, map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "configure a shared volume") {
		t.Fatal(err)
	}
}

func TestJobLogReaderBoundsMemoryAndStopsOnlyItsContext(t *testing.T) {
	parent := context.Background()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	w := jobLogPrefix{cancel: cancel}
	raw := []byte(strings.Repeat("x", 2<<20))
	if n, err := w.Write(raw); err != nil || n != len(raw) {
		t.Fatal(n, err)
	}
	if w.buffer.Len() != 1048577 || !w.full || ctx.Err() == nil || parent.Err() != nil {
		t.Fatal("log limit did not isolate cancellation", w.buffer.Len(), w.full, ctx.Err())
	}
}

func TestJobComposeSelectsOnlyTarget(t *testing.T) {
	var cfg map[string]any
	_ = json.Unmarshal([]byte(`{"services":{"task":{"image":"sha256:fixed","restart":"always","depends_on":{"db":{"condition":"service_healthy"}},"ports":["80:80"],"healthcheck":{"test":["CMD","false"]}},"db":{"image":"never-pull"}},"volumes":{"state":{"name":"sy-app_state"}}}`), &cfg)
	r := model.Release{App: model.App{Engine: "compose", Workload: "job", JobService: "task"}}
	if err := JobCompose(r, cfg); err != nil {
		t.Fatal(err)
	}
	services := cfg["services"].(map[string]any)
	task := services["task"].(map[string]any)
	if len(services) != 1 || task["restart"] != "no" || task["depends_on"] != nil || task["ports"] != nil || task["healthcheck"] != nil {
		t.Fatal(cfg)
	}
	if cfg["volumes"].(map[string]any)["state"].(map[string]any)["name"] != "sy-app_state" {
		t.Fatal("persistent volume name changed")
	}
}
func TestJobComposeRejectsCrossContainerAndReplicas(t *testing.T) {
	for _, raw := range []string{`{"container_name":"shared"}`, `{"volumes_from":["db"]}`, `{"network_mode":"service:db"}`, `{"pid":"service:db"}`, `{"deploy":{"replicas":2}}`, `{"networks":{"default":{"ipv4_address":"172.18.0.2"}}}`} {
		var service map[string]any
		_ = json.Unmarshal([]byte(raw), &service)
		if JobCompose(model.Release{App: model.App{Engine: "dockerfile"}}, map[string]any{"services": map[string]any{"app": service}}) == nil {
			t.Fatal(raw)
		}
	}
}
