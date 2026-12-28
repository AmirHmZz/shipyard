package control

import (
	"context"

	"shipyard/internal/model"
)

func (c *Controller) DeleteAuthProfile(ctx context.Context, app model.Resource, id string) error {
	spec, err := model.Decode[model.App](app)
	if err != nil {
		return err
	}
	// An in-flight proxy generation may still reference a rule just detached in the UI.
	unlock, err := c.lock(ctx, "proxy:"+spec.ServerID)
	if err != nil {
		return err
	}
	defer unlock()
	return c.Store.DeleteAuthProfile(ctx, app.ID, id)
}
