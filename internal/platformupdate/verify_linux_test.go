package platformupdate

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestReadinessRefreshesIngressAfterStartup(t *testing.T) {
	s, installed, _ := fixture(t)
	ctx := context.Background()
	pauses := 0
	r := &Runner{Store: s.Store, Command: func(context.Context, ...string) ([]byte, error) {
		return nil, errors.New("container still starting")
	}, Pause: func(context.Context, time.Duration) error {
		pauses++
		if pauses > 1 {
			return errors.New("readiness kept stale ingress settings")
		}
		// Reproduce the local server appearing after verification has begun.
		_, err := s.Store.Pool.Exec(ctx, `INSERT INTO resources(id,kind,name,data)
			VALUES('shipyard-local','server','Local host','{}');
			INSERT INTO settings(key,value) VALUES('ingress:shipyard-local','{"mode":"active"}')`)
		return err
	}}
	err := r.verify(ctx, installed)
	if err == nil || !strings.Contains(err.Error(), "dashboard public ingress IP is missing") || pauses != 1 {
		t.Fatalf("did not refresh newly active ingress: pauses=%d, error=%v", pauses, err)
	}
}
