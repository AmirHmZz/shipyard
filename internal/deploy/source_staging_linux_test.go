package deploy

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"shipyard/internal/model"
)

type stagingShell struct{}

func (stagingShell) Close() error { return nil }

func (s stagingShell) Run(ctx context.Context, cmd string, in io.Reader, out io.Writer) error {
	var stderr bytes.Buffer
	if err := s.RunSeparated(ctx, cmd, in, out, &stderr); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	return nil
}

func (stagingShell) RunSeparated(ctx context.Context, cmd string, in io.Reader, out, stderr io.Writer) error {
	command := exec.CommandContext(ctx, "sh", "-c", cmd)
	command.Stdin, command.Stdout, command.Stderr = in, out, stderr
	return command.Run()
}

func TestStagedSourceResumesAndPreservesChangedFiles(t *testing.T) {
	ctx := context.Background()
	r := model.Release{Directory: t.TempDir()}
	build := func(attempt string) Engine {
		return Engine{Remote: stagingShell{}, BuildDirectory: filepath.Join(r.Directory, ".build-attempts", attempt), Log: io.Discard}
	}
	archive := func(out io.Writer) error {
		const content = "original"
		w := tar.NewWriter(out)
		if err := w.WriteHeader(&tar.Header{Name: "source.txt", Mode: 0600, Size: int64(len(content))}); err != nil {
			return err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return err
		}
		if err := w.WriteHeader(&tar.Header{Name: "link", Mode: 0777, Typeflag: tar.TypeSymlink, Linkname: "source.txt"}); err != nil {
			return err
		}
		return w.Close()
	}
	failed := build("failed")
	if err := failed.Transfer(ctx, r, func(out io.Writer) error {
		if err := archive(out); err != nil {
			return err
		}
		return errors.New("source producer interrupted")
	}); err == nil {
		t.Fatal("partial source was published")
	}
	if _, err := os.Stat(filepath.Join(r.Directory, "source")); !os.IsNotExist(err) {
		t.Fatal("source published before transfer completed", err)
	}
	first := build("first")
	if err := first.Transfer(ctx, r, archive); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(r.Directory, ".shipyard-source.sha256"))
	if err != nil || !strings.Contains(string(manifest), " L ./link\n") || !strings.Contains(string(manifest), "  ./source.txt\n") {
		t.Fatal("incomplete ownership manifest", string(manifest), err)
	}
	retry := build("retry")
	if err = retry.Transfer(ctx, r, archive); err != nil {
		t.Fatal("identical source could not resume", err)
	}
	changed := filepath.Join(r.Directory, "source", "source.txt")
	if err = os.WriteFile(changed, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	retry = build("conflict")
	if err = retry.Transfer(ctx, r, archive); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatal("changed source did not block publication", err)
	}
	raw, err := os.ReadFile(changed)
	if err != nil || string(raw) != "modified" {
		t.Fatal("modified file was overwritten", err)
	}
}
