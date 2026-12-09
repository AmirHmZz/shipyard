package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/db"
	"shipyard/internal/model"
	"shipyard/internal/remote"
)

type DetectedIngressAddress struct {
	Address   string `json:"address"`
	Interface string `json:"interface"`
}

type IngressMigrationStatus struct {
	State string `json:"state"`
	Error string `json:"error"`
}

type ServerIngress struct {
	Addresses      []model.Resource         `json:"addresses"`
	Detected       []DetectedIngressAddress `json:"detected"`
	DiscoveryError string                   `json:"discoveryError"`
	Migration      *IngressMigrationStatus  `json:"migration"`
}

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")

func DiscoverIngress(ctx context.Context, node remote.Executor) ([]DetectedIngressAddress, error) {
	raw, err := remote.Output(ctx, node, "ip", "-j", "address", "show", "scope", "global")
	if err != nil {
		return nil, fmt.Errorf("could not read host addresses with iproute2: %w", err)
	}
	return parseIngressAddresses([]byte(raw))
}

func parseIngressAddresses(raw []byte) ([]DetectedIngressAddress, error) {
	var links []struct {
		Name      string `json:"ifname"`
		Addresses []struct {
			Local      string `json:"local"`
			Scope      string `json:"scope"`
			Temporary  bool   `json:"temporary"`
			Tentative  bool   `json:"tentative"`
			Deprecated bool   `json:"deprecated"`
			FailedDAD  bool   `json:"dadfailed"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(raw, &links); err != nil {
		return nil, fmt.Errorf("decode host interface addresses: %w", err)
	}
	addresses := []DetectedIngressAddress{}
	for _, link := range links {
		for _, entry := range link.Addresses {
			if entry.Scope != "global" || entry.Temporary || entry.Tentative || entry.Deprecated || entry.FailedDAD {
				continue
			}
			ip, err := netip.ParseAddr(entry.Local)
			ip = ip.Unmap()
			if err == nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !carrierNAT.Contains(ip) {
				addresses = append(addresses, DetectedIngressAddress{ip.String(), link.Name})
			}
		}
	}
	sort.Slice(addresses, func(i, j int) bool {
		if addresses[i].Address == addresses[j].Address {
			return addresses[i].Interface < addresses[j].Interface
		}
		return addresses[i].Address < addresses[j].Address
	})
	return addresses, nil
}

func (c *Controller) ServerIngress(ctx context.Context, server string) (ServerIngress, error) {
	out := ServerIngress{Detected: []DetectedIngressAddress{}, Addresses: []model.Resource{}}
	rows, err := c.Store.Children(ctx, server, "ingress-address")
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		row.CanWrite = true
		out.Addresses = append(out.Addresses, c.Store.Public(row))
	}
	state, err := c.Store.IngressState(ctx, server)
	if err != nil {
		return out, err
	}
	if state.Mode == "pending" {
		status := IngressMigrationStatus{State: "queued"}
		err = c.Store.Pool.QueryRow(ctx, "SELECT state,last_error FROM jobs WHERE dedupe=$1", "ingress-migration:"+server).Scan(&status.State, &status.Error)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		out.Migration = &status
	}
	node, _, err := c.connect(ctx, server)
	if err == nil {
		defer node.Close()
		out.Detected, err = DiscoverIngress(ctx, node)
	}
	if err != nil {
		out.DiscoveryError = err.Error()
		out.Detected = []DetectedIngressAddress{}
	}
	return out, nil
}

func (c *Controller) RegisterIngressAddress(ctx context.Context, server, raw string) (model.Resource, error) {
	address, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || address.Zone() != "" {
		return model.Resource{}, fmt.Errorf("%w: select a detected public IP", db.ErrConflict)
	}
	unlock, err := c.lock(ctx, "proxy:"+server)
	if err != nil {
		return model.Resource{}, err
	}
	defer unlock()
	node, _, err := c.connect(ctx, server)
	if err != nil {
		return model.Resource{}, err
	}
	defer node.Close()
	detected, err := DiscoverIngress(ctx, node)
	if err != nil {
		return model.Resource{}, err
	}
	for _, item := range detected {
		if item.Address == address.Unmap().String() {
			return c.Store.RegisterIngressAddress(ctx, server, item.Address)
		}
	}
	return model.Resource{}, fmt.Errorf("%w: this public IP is not assigned to the host", db.ErrConflict)
}

func (c *Controller) DeleteIngressAddress(ctx context.Context, address model.Resource) error {
	unlock, err := c.lock(ctx, "proxy:"+address.ParentID)
	if err != nil {
		return err
	}
	defer unlock()
	return c.Store.DeleteIngressAddress(ctx, address.ID)
}

func (c *Controller) migrateIngress(ctx context.Context, server string) error {
	unlock, err := c.lock(ctx, "proxy:"+server)
	if err != nil {
		return err
	}
	defer unlock()
	state, err := c.Store.IngressState(ctx, server)
	if err != nil || state.Mode != "pending" {
		return err
	}
	node, host, err := c.connect(ctx, server)
	if err != nil {
		return err
	}
	defer node.Close()
	spec, err := model.Decode[model.Server](host)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(spec.IPv4)
	if err != nil || !ip.Unmap().Is4() {
		return errors.New("configure the server's assigned public IPv4 to migrate ingress")
	}
	detected, err := DiscoverIngress(ctx, node)
	if err != nil {
		return err
	}
	present := false
	for _, item := range detected {
		present = present || item.Address == ip.Unmap().String()
	}
	if !present {
		return fmt.Errorf("configured public IPv4 %s is not assigned to the host", ip)
	}
	if err = c.Store.SeedIngress(ctx, host); err != nil {
		return err
	}
	return c.syncProxyGeneration(ctx, server, nil, nil, true, nil, func() error {
		if c.Local != nil && server == LocalServerID {
			settings, err := c.dashboardSettings(ctx)
			if err != nil {
				return err
			}
			if settings.ActiveDomain != "" {
				if err = c.verifyDashboardHTTPSAt(ctx, settings.ActiveDomain, []string{net.JoinHostPort(ip.Unmap().String(), "443")}); err != nil {
					return fmt.Errorf("verify dashboard on the migrated address: %w", err)
				}
			}
		}
		return c.commitIngressMigration(ctx, host)
	})
}

func (c *Controller) commitIngressMigration(ctx context.Context, host model.Resource) error {
	server := host.ID
	tx, err := c.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('resource-tree',0))"); err != nil {
		return err
	}
	rows, err := tx.Exec(ctx, `UPDATE settings SET value='{"mode":"active"}' WHERE key=$1 AND EXISTS
		(SELECT FROM resources WHERE id=$2 AND version=$3 AND data->>'deleting' IS DISTINCT FROM 'true')`, db.IngressKey(server), server, host.Version)
	if err != nil {
		return err
	}
	if rows.RowsAffected() != 1 {
		return errors.New("server configuration changed while applying ingress")
	}
	if _, err = tx.Exec(ctx, "DELETE FROM settings WHERE key=$1", ProxySettingsKey(server)); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO jobs(id,kind,resource_id,dedupe)
		SELECT gen_random_uuid()::text,'domain',r.id,'ingress-dns:'||r.id FROM resources r
		JOIN resources a ON a.id=r.parent_id WHERE r.kind='route' AND a.kind='application'
		AND a.id<>$2 AND a.data->>'serverId'=$1 ON CONFLICT(dedupe) DO NOTHING`, server, DashboardID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (c *Controller) DiscoverServerIngress(ctx context.Context, server string) error {
	return c.Store.Enqueue(ctx, "ingress-discovery", server, uuid.NewString(), nil)
}

func (c *Controller) discoverServerIngress(ctx context.Context, server string) error {
	node, _, err := c.connect(ctx, server)
	if err != nil {
		return err
	}
	defer node.Close()
	addresses, err := DiscoverIngress(ctx, node)
	if err != nil {
		return err
	}
	return c.Store.Audit(ctx, "system", "server.ingress_detected", server, "", addresses)
}
