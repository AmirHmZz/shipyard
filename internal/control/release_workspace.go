package control

import (
	"context"
	"encoding/hex"
	"path"
	"sort"
	"strings"

	"shipyard/internal/deploy"
	"shipyard/internal/model"
	"shipyard/internal/remote"
)

func releaseSourceFiles(ctx context.Context, node remote.Executor, directory string) (map[string]string, error) {
	files := map[string]string{}
	for _, name := range []string{".shipyard-files.sha256", ".shipyard-source.sha256"} {
		file := directory + "/" + name
		data, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(file)+"; if [ -f "+remote.Quote(file)+" ]; then cat "+remote.Quote(file)+"; fi")
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(data, "\n") {
			if len(line) <= 66 {
				continue
			}
			digest, file := line[:64], line[66:]
			if _, err := hex.DecodeString(digest); err != nil {
				continue
			}
			switch {
			case name == ".shipyard-source.sha256" && line[64:67] == " L ":
				file = line[67:]
				digest = "symlink:" + digest
			case line[64:66] == "  ":
			default:
				continue
			}
			if name == ".shipyard-source.sha256" && strings.HasPrefix(file, "./") {
				file = directory + "/source/" + strings.TrimPrefix(file, "./")
			}
			if strings.HasPrefix(file, directory+"/source/") && path.Clean(file) == file {
				files[file] = digest
			}
		}
	}
	return files, nil
}

func managedReleaseFile(tail string) bool {
	switch tail {
	case "inline-compose.yaml", "runtime.json", "build.json", "build.env", "auth/config.json",
		".shipyard-files.sha256", ".shipyard-source.sha256":
		return true
	}
	return strings.HasPrefix(tail, "secret-") && model.ValidEnv(strings.TrimPrefix(tail, "secret-"))
}

func removeLegacyBuildFiles(ctx context.Context, node remote.Executor, r model.Release, containers []deletionContainer) (bool, error) {
	files := []string{"build.env", "build.json", "auth/config.json"}
	for name := range r.BuildSecrets {
		if model.ValidEnv(name) {
			files = append(files, "secret-"+name)
		}
	}
	var pending bool
	for _, file := range files {
		p := r.Directory + "/" + file
		if workspaceBound(p, containers) {
			pending = true
			continue
		}
		if _, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(p)+"; "+
			remote.Command("rm", "-f", "--", p)); err != nil {
			return true, err
		}
	}
	return pending, nil
}

// Keep the manifest until all other verified files have been removed. On
// retry, the same manifest still identifies any files left by the last pass.
func removeReleaseWorkspace(ctx context.Context, node remote.Executor, r model.Release) (bool, error) {
	source, err := releaseSourceFiles(ctx, node, r.Directory)
	if err != nil {
		return false, err
	}
	out, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(r.Directory)+"; if [ -d "+
		remote.Quote(r.Directory)+" ]; then "+remote.Command("find", r.Directory, "-xdev", "-printf", "%y %p\\0")+"; fi")
	if err != nil {
		return false, err
	}
	var review bool
	var directories []string
	var files, manifests []deletionFile
	for _, entry := range strings.Split(out, "\x00") {
		if len(entry) < 3 {
			continue
		}
		p := entry[2:]
		if path.Clean(p) != p || strings.ContainsAny(p, "\r\n") || !pathsOverlap(p, r.Directory) || len(p) < len(r.Directory) {
			review = true
			continue
		}
		if entry[0] == 'd' {
			directories = append(directories, p)
			continue
		}
		tail := strings.TrimPrefix(p, r.Directory+"/")
		expected := source[p]
		if entry[0] == 'l' && strings.HasPrefix(expected, "symlink:") {
			digest, err := sourceLinkDigest(ctx, node, p)
			if err != nil {
				return false, err
			}
			if digest == expected {
				files = append(files, deletionFile{Path: p, Hash: digest})
			} else {
				review = true
			}
			continue
		}
		if entry[0] != 'f' || expected == "" && !managedReleaseFile(tail) {
			review = true
			continue
		}
		checksum, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(p)+"; "+remote.Command("sha256sum", "--", p))
		if err != nil {
			return false, err
		}
		digest, _, _ := strings.Cut(checksum, " ")
		if expected != "" && digest != expected {
			review = true
			continue
		}
		file := deletionFile{Path: p, Hash: digest}
		if tail == ".shipyard-files.sha256" || tail == ".shipyard-source.sha256" {
			manifests = append(manifests, file)
		} else {
			files = append(files, file)
		}
	}
	for _, file := range append(files, manifests...) {
		if err = removeDeletionFile(ctx, node, file); err != nil {
			return false, err
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(directories)))
	for _, dir := range directories {
		if _, err = deploy.Output(ctx, node, "sh", "-c", safeFileCheck(dir)+
			"; if [ -d "+remote.Quote(dir)+" ]; then rmdir -- "+remote.Quote(dir)+" 2>/dev/null || test -d "+remote.Quote(dir)+"; fi"); err != nil {
			return false, err
		}
	}
	return review, nil
}

func sourceLinkDigest(ctx context.Context, node remote.Executor, p string) (string, error) {
	raw, err := deploy.Output(ctx, node, "sh", "-c", safeFileCheck(path.Dir(p))+"; [ -L "+
		remote.Quote(p)+" ]; "+remote.Command("readlink", "-z", "--", p)+" | sha256sum")
	digest, _, _ := strings.Cut(raw, " ")
	return "symlink:" + digest, err
}
