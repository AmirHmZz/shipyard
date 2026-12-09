package remote

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type lockShellNode struct{ Node }

func (n lockShellNode) Run(ctx context.Context, cmd string, in io.Reader, out io.Writer) error {
	return n.RunSeparated(ctx, cmd, in, out, io.Discard)
}

func (lockShellNode) RunSeparated(ctx context.Context, cmd string, in io.Reader, out, stderr io.Writer) error {
	command := exec.CommandContext(ctx, "sh", "-c", cmd)
	command.Stdin, command.Stdout, command.Stderr = in, out, stderr
	return command.Run()
}

type startedCommand chan struct{}

func (s startedCommand) Write(b []byte) (int, error) {
	close(s)
	return len(b), nil
}

func TestDeploymentLockWaitsForRunningCommandAndFencesSupersededWriter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	node := lockShellNode{}
	first, err := lockDeployment(ctx, node, root, "app")
	if err != nil {
		t.Fatal(err)
	}
	started := make(startedCommand)
	done := make(chan error, 1)
	output := filepath.Join(root, "result")
	go func() {
		done <- first.Run(ctx, "printf ready; sleep 0.1; printf completed > "+Quote(output), nil, started)
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	next, err := lockDeployment(ctx, node, root, "app")
	if err != nil {
		t.Fatal(err)
	}
	defer next.Release(ctx)
	raw, err := os.ReadFile(output)
	if err != nil || string(raw) != "completed" {
		t.Fatal("replacement acquired the lock before the command finished", err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = first.Run(ctx, Command("rm", "--", output), nil, io.Discard); err == nil {
		t.Fatal("superseded command was allowed to write")
	}
	first.Release(ctx)
	if err = next.Run(ctx, Command("test", "-f", output), nil, io.Discard); err != nil {
		t.Fatal("superseded release invalidated the active lock or removed the file", err)
	}
}
