package remote

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
)

// DeploymentLock fences delayed SSH commands after a controller disconnects.
// Each command holds the host lock until it exits, including long Docker builds.
type DeploymentLock struct {
	Node
	file, generation, token string
}

func LockDeployment(ctx context.Context, node Node, app string) (*DeploymentLock, error) {
	return lockDeployment(ctx, node, Root, app)
}

func lockDeployment(ctx context.Context, node Node, root, app string) (*DeploymentLock, error) {
	key := sha256.Sum256([]byte(app))
	d := &DeploymentLock{
		Node: node, file: fmt.Sprintf("%s/locks/deploy-%x.lock", root, key[:2]),
		generation: fmt.Sprintf("%s/locks/deploy-%x.generation", root, key),
		token:      uuid.NewString(),
	}
	dir := root + "/locks"
	if err := node.Run(ctx, Command("sh", "-c", "set -eu; umask 077; test ! -L "+Quote(root)+
		"; test ! -L "+Quote(dir)+"; "+Command("mkdir", "-p", dir)+"; test ! -L "+Quote(d.file)), nil, io.Discard); err != nil {
		return nil, err
	}
	if err := node.Run(ctx, d.locked("set -eu; umask 077; test ! -L "+Quote(d.generation)+
		"; printf '%s' "+Quote(d.token)+" > "+Quote(d.generation)), nil, io.Discard); err != nil {
		return nil, fmt.Errorf("acquire deployment host lock: %w", err)
	}
	return d, nil
}

func (d *DeploymentLock) locked(script string) string {
	return Command("flock", "-w", "60", d.file, "sh", "-c", script)
}

func (d *DeploymentLock) fenced(cmd string) string {
	return d.locked("test ! -L " + Quote(d.generation) + " && test \"$(cat " + Quote(d.generation) + " 2>/dev/null)\" = " + Quote(d.token) +
		" || { echo 'Deployment host operation was superseded' >&2; exit 1; }; exec sh -c " + Quote(cmd))
}

func (d *DeploymentLock) Run(ctx context.Context, cmd string, in io.Reader, out io.Writer) error {
	return d.Node.Run(ctx, d.fenced(cmd), in, out)
}

func (d *DeploymentLock) RunSeparated(ctx context.Context, cmd string, in io.Reader, out, stderr io.Writer) error {
	return d.Node.RunSeparated(ctx, d.fenced(cmd), in, out, stderr)
}

func (d *DeploymentLock) Release(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = d.Run(ctx, Command("rm", "-f", "--", d.generation), nil, io.Discard)
}
