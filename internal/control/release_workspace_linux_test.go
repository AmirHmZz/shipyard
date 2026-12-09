package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"shipyard/internal/model"
	"shipyard/internal/remote"
)

type workspaceShell struct {
	remote.Executor
	root string
}

func (s workspaceShell) Run(ctx context.Context, cmd string, in io.Reader, out io.Writer) error {
	return s.RunSeparated(ctx, cmd, in, out, io.Discard)
}

func (s workspaceShell) RunSeparated(ctx context.Context, cmd string, in io.Reader, out, stderr io.Writer) error {
	command := exec.CommandContext(ctx, "sh", "-c", strings.ReplaceAll(cmd, remote.Root, s.root))
	var stdout bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = in, &stdout, stderr
	if err := command.Run(); err != nil {
		return err
	}
	_, err := io.WriteString(out, strings.ReplaceAll(stdout.String(), s.root, remote.Root))
	return err
}

func TestReleaseWorkspaceRemovesVerifiedFilesAndPreservesChangedData(t *testing.T) {
	root := t.TempDir()
	r := model.Release{ID: uuid.NewString()}
	r.Directory = releaseDirectory(r.ID)
	dir := filepath.Join(root, "releases", r.ID)
	source := filepath.Join(dir, "source")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	verified := filepath.Join(source, "verified")
	changed := filepath.Join(source, "changed")
	unknown := filepath.Join(source, "unknown")
	target := filepath.Join(root, "outside")
	link := filepath.Join(source, "link")
	write(verified, "original")
	write(changed, "new data")
	write(unknown, "local data")
	write(target, "untouched")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, "runtime.json"), "{}")
	manifest := fmt.Sprintf("%x  ./verified\n%x  ./changed\n%x L ./link\n",
		sha256.Sum256([]byte("original")), sha256.Sum256([]byte("original")), sha256.Sum256([]byte(target+"\x00")))
	write(filepath.Join(dir, ".shipyard-source.sha256"), manifest)
	review, err := removeReleaseWorkspace(context.Background(), workspaceShell{root: root}, r)
	if err != nil || !review {
		t.Fatal("expected cleanup with files to review", review, err)
	}
	for _, file := range []string{verified, link, filepath.Join(dir, "runtime.json")} {
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatalf("verified release file remains: %s (%v)", file, err)
		}
	}
	for file, want := range map[string]string{changed: "new data", unknown: "local data", target: "untouched"} {
		data, err := os.ReadFile(file)
		if err != nil || string(data) != want {
			t.Fatalf("protected file changed: %s (%v)", file, err)
		}
	}
}
