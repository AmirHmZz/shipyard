package deploy

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"shipyard/internal/model"
)

type JobConfigurationError struct{ Message string }

func (e *JobConfigurationError) Error() string { return e.Message }

func jobConfigurationError(format string, args ...any) error {
	return &JobConfigurationError{Message: fmt.Sprintf(format, args...)}
}

func (e *Engine) serviceJobCompose(ctx context.Context, r model.Release, run model.JobRun, a model.JobAttempt, cfg map[string]any) (string, map[string]any, error) {
	name := run.Service
	if name == "" && len(r.Images) == 1 {
		for service := range r.Images {
			name = service
		}
	}
	services, _ := cfg["services"].(map[string]any)
	service, ok := services[name].(map[string]any)
	if !ok || r.Images[name] == "" {
		return "", nil, jobConfigurationError("Select a service available in the current deployment")
	}
	if len(run.Command) == 0 {
		return "", nil, jobConfigurationError("Set an executable for this job")
	}
	if mode, _ := service["network_mode"].(string); strings.Contains(mode, ":") {
		return "", nil, jobConfigurationError("The selected service shares another container's network namespace")
	}
	for _, key := range []string{"container_name", "hostname", "depends_on", "ports", "links", "external_links", "scale", "pid", "ipc", "post_start", "pre_stop"} {
		delete(service, key)
	}
	if d, ok := service["deploy"].(map[string]any); ok {
		for _, key := range []string{"replicas", "mode", "restart_policy"} {
			delete(d, key)
		}
	}
	service["image"] = r.Images[name]
	service["entrypoint"] = run.Command[:1]
	service["command"] = run.Command[1:]
	service["restart"] = "no"
	service["healthcheck"] = map[string]any{"disable": true}
	cfg["services"] = map[string]any{a.Container: service}
	configureServiceJobNetworks(r, name, service, cfg)
	if err := e.configureServiceJobMounts(ctx, r, name, service, cfg); err != nil {
		return "", nil, err
	}
	return a.Container, service, nil
}

func configureServiceJobNetworks(r model.Release, source string, service, cfg map[string]any) {
	networks := map[string]any{}
	if service["network_mode"] == nil {
		declared, _ := cfg["networks"].(map[string]any)
		memberships, _ := service["networks"].(map[string]any)
		if len(memberships) == 0 {
			memberships = map[string]any{"default": nil}
		}
		for key := range memberships {
			spec, _ := declared[key].(map[string]any)
			name, _ := spec["name"].(string)
			if name == "" {
				name = Project(r) + "_" + key
				if external, _ := spec["external"].(bool); external {
					name = key
				}
			}
			networks[key] = map[string]any{"name": name, "external": true}
			// The job receives a dynamic address and its own Compose DNS name.
			memberships[key] = nil
		}
		seen := map[string]bool{}
		for _, raw := range networks {
			seen[raw.(map[string]any)["name"].(string)] = true
		}
		for _, endpoint := range r.Networks {
			if endpoint.Service != source || endpoint.Ingress || endpoint.DockerName == "" || seen[endpoint.DockerName] {
				continue
			}
			seen[endpoint.DockerName] = true
			key := "shipyard_job_" + endpoint.NetworkID
			networks[key] = map[string]any{"name": endpoint.DockerName, "external": true}
			memberships[key] = nil
		}
		service["networks"] = memberships
	}
	cfg["networks"] = networks
}

type serviceJobMount struct {
	Type        string
	Name        string
	Source      string
	Destination string
	Propagation string
	RW          bool
}

type serviceJobReplica struct{ Mounts []serviceJobMount }

func (e *Engine) configureServiceJobMounts(ctx context.Context, r model.Release, source string, service, cfg map[string]any) error {
	ids, err := Output(ctx, e.Remote, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+Project(r),
		"--filter", "label=com.docker.compose.service="+source, "--filter", "label=shipyard.release="+r.ID)
	if err != nil {
		return err
	}
	declared, _ := cfg["volumes"].(map[string]any)
	volumes := map[string]any{}
	mounts, _ := service["volumes"].([]any)
	explicit := map[string]bool{}
	anonymous := map[string]map[string]any{}
	inherited, _ := service["volumes_from"].([]any)
	delete(service, "volumes_from")
	if len(inherited) != 0 {
		for _, kind := range []string{"configs", "secrets"} {
			items, _ := service[kind].([]any)
			for _, item := range items {
				explicit[serviceJobFileTarget(kind, item)] = true
			}
		}
	}
	resolved := []any{}
	for _, raw := range mounts {
		mount, _ := raw.(map[string]any)
		target, _ := mount["target"].(string)
		key, _ := mount["source"].(string)
		if mount["type"] == "volume" && key == "" {
			anonymous[target] = mount
			continue
		}
		explicit[target] = true
		if mount["type"] == "volume" {
			volumes[key] = declared[key]
		}
		resolved = append(resolved, raw)
	}
	// Inspect stopped replicas too. Dockerfile VOLUME instructions can add a
	// mount that is absent from the rendered Compose document.
	files := strings.Fields(ids)
	var replicas []serviceJobReplica
	if len(files) != 0 {
		out, err := Output(ctx, e.Remote, append([]string{"docker", "inspect"}, files...)...)
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(out), &replicas); err != nil {
			return err
		}
	} else {
		if len(anonymous) != 0 || len(inherited) != 0 {
			return jobConfigurationError("Cannot resolve the selected service's volumes without a retained container")
		}
		out, err := Output(ctx, e.Remote, "docker", "image", "inspect", r.Images[source])
		if err != nil {
			return err
		}
		var images []struct {
			Config struct{ Volumes map[string]any }
		}
		if err := json.Unmarshal([]byte(out), &images); err != nil {
			return err
		}
		if len(images) != 1 {
			return jobConfigurationError("Cannot identify the deployed service image")
		}
		for target := range images[0].Config.Volumes {
			if !explicit[target] {
				return jobConfigurationError("Mount %q has no retained source volume; configure a shared volume", target)
			}
		}
	}
	bindings, err := resolveServiceJobMounts(replicas, explicit, len(inherited) != 0)
	if err != nil {
		return err
	}
	for target := range anonymous {
		if _, found := bindings[target]; !found {
			return jobConfigurationError("Mount %q has no retained source volume; configure a shared volume", target)
		}
	}
	targets := make([]string, 0, len(bindings))
	for target := range bindings {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	for _, target := range targets {
		mount := bindings[target]
		if mount.Type == "bind" {
			options := map[string]any{"create_host_path": false}
			if mount.Propagation != "" {
				options["propagation"] = mount.Propagation
			}
			spec := map[string]any{"type": "bind", "source": mount.Source, "target": target, "read_only": !mount.RW, "bind": options}
			resolved = append(resolved, spec)
			continue
		}
		// A synthetic external volume reference keeps Compose and cleanup from
		// taking ownership of the selected service's anonymous volume.
		key := "shipyard_job_volume_" + mount.Name
		volumes[key] = map[string]any{"name": mount.Name, "external": true}
		spec := anonymous[target]
		if spec == nil {
			spec = map[string]any{"type": "volume", "target": target, "read_only": !mount.RW}
		}
		spec["source"] = key
		options, _ := spec["volume"].(map[string]any)
		if options == nil {
			options = map[string]any{}
			spec["volume"] = options
		}
		options["nocopy"] = true
		resolved = append(resolved, spec)
	}
	service["volumes"] = resolved
	cfg["volumes"] = volumes
	return nil
}

func serviceJobFileTarget(kind string, item any) string {
	source, _ := item.(string)
	if spec, ok := item.(map[string]any); ok {
		if target, ok := spec["target"].(string); ok && target != "" {
			if kind == "secrets" && !strings.HasPrefix(target, "/") {
				return "/run/secrets/" + target
			}
			return target
		}
		source, _ = spec["source"].(string)
	}
	if kind == "secrets" {
		return "/run/secrets/" + source
	}
	return "/" + source
}

func resolveServiceJobMounts(replicas []serviceJobReplica, explicit map[string]bool, includeBinds bool) (map[string]serviceJobMount, error) {
	bindings := map[string]serviceJobMount{}
	counts := map[string]int{}
	for _, replica := range replicas {
		for _, mount := range replica.Mounts {
			if explicit[mount.Destination] || (mount.Type != "volume" && !(includeBinds && mount.Type == "bind")) {
				continue
			}
			old, exists := bindings[mount.Destination]
			if exists && old != mount {
				return nil, jobConfigurationError("Mount %q differs across service replicas; configure a shared volume", mount.Destination)
			}
			bindings[mount.Destination] = mount
			counts[mount.Destination]++
		}
	}
	for target, count := range counts {
		if count != len(replicas) {
			return nil, jobConfigurationError("Mount %q differs across service replicas; configure a shared volume", target)
		}
	}
	return bindings, nil
}

// Compose interpolates its input even when the file was rendered previously.
func escapeJobComposeValues(value any) any {
	switch v := value.(type) {
	case string:
		return strings.ReplaceAll(v, "$", "$$")
	case []string:
		args := make([]string, len(v))
		for i, arg := range v {
			args[i] = strings.ReplaceAll(arg, "$", "$$")
		}
		return args
	case []any:
		for i, item := range v {
			v[i] = escapeJobComposeValues(item)
		}
	case map[string]any:
		for key, item := range v {
			v[key] = escapeJobComposeValues(item)
		}
	}
	return value
}
