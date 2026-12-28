package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"shipyard/internal/db"
	"shipyard/internal/model"
	"shipyard/internal/outbound"
	"shipyard/internal/providers"
	"shipyard/internal/proxy"
)

type DomainState struct {
	RouteID     string        `json:"routeId"`
	Domain      string        `json:"domain"`
	DNS         string        `json:"dns"`
	Propagation string        `json:"propagation"`
	Certificate string        `json:"certificate"`
	Routing     string        `json:"routing"`
	Error       string        `json:"error"`
	ExpiresAt   *time.Time    `json:"expiresAt"`
	Records     []ownedRecord `json:"records"`
	Sync        *DomainSync   `json:"sync,omitempty"`
}
type DomainSync struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error"`
}
type ownedRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Owned   bool   `json:"owned"`
}

func (c *Controller) certificateAuthority() string {
	if issuer, ok := c.Issuer.(interface{ DirectoryURL() string }); ok {
		return issuer.DirectoryURL()
	}
	return ""
}

func (c *Controller) DNS(ctx context.Context, zoneID string) (providers.DNSProvider, model.Zone, model.DNS, error) {
	zone, e := c.Store.Resource(ctx, zoneID)
	if e != nil {
		return nil, model.Zone{}, model.DNS{}, e
	}
	z, e := model.Decode[model.Zone](zone)
	if e != nil {
		return nil, z, model.DNS{}, e
	}
	r, e := c.Store.Resource(ctx, zone.ParentID)
	if e != nil {
		return nil, z, model.DNS{}, e
	}
	d, e := model.Decode[model.DNS](r)
	if e != nil {
		return nil, z, d, e
	}
	secrets, e := c.Store.Secrets(r)
	if e != nil {
		return nil, z, d, e
	}
	provider, e := c.DNSConnection(ctx, d, secrets["token"])
	return provider, z, d, e
}

func (c *Controller) DNSConnection(ctx context.Context, d model.DNS, token string) (providers.DNSProvider, error) {
	if c.DNSFactory != nil {
		return c.DNSFactory(d.Provider, token), nil
	}
	client, e := outbound.Client(ctx, c.Store, d.ProxyID)
	if e != nil {
		return nil, e
	}
	p := providers.NewDNS(d.Provider, token)
	p.HTTP = client
	return p, nil
}
func (c *Controller) domain(ctx context.Context, id, mode string) (result error) {
	rr, e := c.Store.Resource(ctx, id)
	if e != nil {
		return e
	}
	if rr.ParentID == DashboardID {
		s, e := c.dashboardSettings(ctx)
		if e != nil {
			return e
		}
		if s.RouteID != id {
			return c.renewDashboard(ctx, id)
		}
		return c.dashboardJob(ctx, "dashboard-apply", func() []byte { raw, _ := json.Marshal(map[string]int{"version": s.Version}); return raw }())
	}
	route, e := model.Decode[model.Route](rr)
	if e != nil {
		return e
	}
	// Record intent before provider, host, and lock setup can fail or wait.
	dnsState, certificateState := "pending", "pending"
	if route.ZoneID == "" {
		dnsState = "unmanaged"
	}
	if route.TLS != "terminate" {
		certificateState = "off"
	}
	_, e = c.Store.Pool.Exec(ctx, `INSERT INTO domain_state(route_id,zone_id,domain,dns_state,propagation_state,certificate_state) VALUES($1,NULLIF($2,''),$3,$4,$4,$5) ON CONFLICT(route_id) DO NOTHING`, id, route.ZoneID, route.Domain, dnsState, certificateState)
	if e != nil {
		return e
	}
	phase := "dns"
	defer func() {
		if result != nil {
			_, _ = c.Store.Pool.Exec(context.WithoutCancel(ctx), "UPDATE domain_state SET last_error=$2,updated_at=now() WHERE route_id=$1", id, result.Error())
			_ = c.Emit(context.WithoutCancel(ctx), phase+".failed", rr.TeamID, rr.ID, map[string]string{"error": result.Error()})
		}
	}()
	if route.ZoneID == "" {
		app, e := c.Store.Resource(ctx, rr.ParentID)
		if e != nil {
			return e
		}
		spec, e := model.Decode[model.App](app)
		if e != nil {
			return e
		}
		if e = c.applyRouteIngress(ctx, spec.ServerID, rr, route.IngressAddressID); e != nil {
			return e
		}
		return c.syncProxy(ctx, spec.ServerID, nil)
	}
	app, e := c.Store.Resource(ctx, rr.ParentID)
	if e != nil {
		return e
	}
	spec, e := model.Decode[model.App](app)
	if e != nil {
		return e
	}
	server, e := c.Store.Resource(ctx, spec.ServerID)
	if e != nil {
		return e
	}
	host, e := model.Decode[model.Server](server)
	if e != nil {
		return e
	}
	provider, zone, providerSpec, e := c.DNS(ctx, route.ZoneID)
	if e != nil {
		return e
	}
	name, e := model.Domain(route.Domain)
	if e != nil {
		return e
	}
	if name != zone.Domain && !strings.HasSuffix(name, "."+zone.Domain) {
		return errors.New("domain does not belong to the selected zone")
	}
	certificateName := name
	if spec.PreviewOf != "" && spec.PreviewDomain != "" && strings.HasSuffix(name, "."+strings.TrimPrefix(spec.PreviewDomain, "*.")) {
		certificateName = spec.PreviewDomain
	}
	unlock, e := c.lock(ctx, "dns:"+route.ZoneID+":"+name)
	if e != nil {
		return e
	}
	defer unlock()
	_, e = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET certificate_domain=$2 WHERE route_id=$1", id, certificateName)
	if e != nil {
		return e
	}
	var stored []byte
	if e = c.Store.Pool.QueryRow(ctx, "SELECT records FROM domain_state WHERE route_id=$1", id).Scan(&stored); e != nil {
		return e
	}
	owned := []ownedRecord{}
	_ = json.Unmarshal(stored, &owned)
	records, e := provider.Records(ctx, zone.ProviderZoneID)
	if e != nil {
		return e
	}
	matches := providers.Matching(records, name)
	expected := map[string]string{}
	ingress, e := c.Store.IngressState(ctx, server.ID)
	if e != nil {
		return e
	}
	if ingress.Mode == "pending" {
		return errors.New("deployment server is waiting for ingress migration")
	}
	if ingress.Mode == "active" {
		resource, err := c.Store.Resource(ctx, route.IngressAddressID)
		if err != nil || resource.Kind != "ingress-address" || resource.ParentID != server.ID {
			return errors.New("the route requires an ingress IP on its deployment server")
		}
		spec, err := model.Decode[model.IngressAddress](resource)
		if err != nil {
			return err
		}
		kind := "AAAA"
		if net.ParseIP(spec.Address).To4() != nil {
			kind = "A"
		}
		expected[kind] = spec.Address
	} else {
		if host.IPv4 != "" {
			expected["A"] = host.IPv4
		}
		if host.IPv6 != "" {
			expected["AAAA"] = host.IPv6
		}
	}
	if len(expected) == 0 {
		return errors.New("configure the deployment server's public IPv4 or IPv6 address")
	}
	tracked := map[string]ownedRecord{}
	for _, r := range owned {
		tracked[r.ID] = r
	}
	// Other paths for the same hostname may share records created by Shipyard.
	rows, e := c.Store.Pool.Query(ctx, "SELECT records FROM domain_state WHERE domain=$1 AND zone_id=$2 AND route_id<>$3", name, route.ZoneID, id)
	if e != nil {
		return e
	}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return e
		}
		var shared []ownedRecord
		if e = json.Unmarshal(raw, &shared); e != nil {
			rows.Close()
			return e
		}
		for _, r := range shared {
			tracked[r.ID] = r
		}
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	var replace, removeOwned []model.DNSRecord
	keep := map[string]ownedRecord{}
	update := map[string]model.DNSRecord{}
	for _, record := range matches {
		if record.Type != "A" && record.Type != "AAAA" && record.Type != "CNAME" {
			continue
		}
		previous, known := tracked[record.ID]
		wanted := expected[record.Type]
		matchingAddress := net.ParseIP(wanted) != nil && net.ParseIP(wanted).Equal(net.ParseIP(record.Content))
		if matchingAddress && !record.Proxied && (known || mode == "adopt") {
			if kept := keep[record.Type]; kept.ID == "" || ingress.Mode != "active" {
				keep[record.Type] = ownedRecord{record.ID, record.Type, record.Name, record.Content, previous.Owned}
				continue
			}
		}
		if ingress.Mode == "active" && known && previous.Owned && previous.Content == record.Content && record.Type == previous.Type && !record.Proxied {
			if wanted != "" && keep[record.Type].ID == "" && update[record.Type].ID == "" {
				update[record.Type] = record
			} else {
				removeOwned = append(removeOwned, record)
			}
			continue
		}
		if mode != "replace" {
			_, _ = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET dns_state='conflict' WHERE route_id=$1", id)
			return errors.New("DNS record conflict: explicitly adopt matching records or replace conflicting address/CNAME records")
		}
		replace = append(replace, record)
		delete(tracked, record.ID)
	}
	for kind, record := range update {
		if keep[kind].ID != "" {
			removeOwned = append(removeOwned, record)
			delete(update, kind)
		}
	}
	if ingress.Mode == "active" {
		phase = "routing"
		if e = c.applyRouteIngress(ctx, spec.ServerID, rr, route.IngressAddressID); e != nil {
			return e
		}
		phase = "dns"
	}
	for _, record := range replace {
		if e = provider.Delete(ctx, zone.ProviderZoneID, record.ID); e != nil {
			return e
		}
	}
	owned = nil
	for kind, content := range expected {
		if current := keep[kind]; current.ID != "" {
			owned = append(owned, current)
		} else {
			request := update[kind]
			if request.ID == "" {
				request = model.DNSRecord{Type: kind, Name: name, TTL: 120}
			}
			request.Content = content
			record, e := provider.Put(ctx, zone.ProviderZoneID, request)
			if e != nil {
				return e
			}
			owned = append(owned, ownedRecord{record.ID, kind, name, content, true})
		}
		pending := append([]ownedRecord{}, owned...)
		for _, record := range removeOwned {
			pending = append(pending, tracked[record.ID])
		}
		raw, _ := json.Marshal(pending)
		if _, e = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET records=$2 WHERE route_id=$1", id, raw); e != nil {
			return e
		}
	}
	for _, record := range removeOwned {
		if e = provider.Delete(ctx, zone.ProviderZoneID, record.ID); e != nil {
			return e
		}
	}
	raw, _ := json.Marshal(owned)
	_, e = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET records=$2,dns_state='ready',last_error='',updated_at=now() WHERE route_id=$1", id, raw)
	if e != nil {
		return e
	}
	probe := name
	if strings.HasPrefix(probe, "*.") {
		probe = "shipyard-probe." + strings.TrimPrefix(probe, "*.")
	}
	ips, lookupErr := net.DefaultResolver.LookupHost(ctx, probe)
	propagation := "pending"
	if lookupErr == nil && len(ips) > 0 {
		var matched int
		for _, ip := range ips {
			for _, wanted := range expected {
				if net.ParseIP(ip).Equal(net.ParseIP(wanted)) {
					propagation = "ready"
					matched++
					break
				}
			}
		}
		if ingress.Mode == "active" && matched != len(ips) {
			propagation = "pending"
		}
	}
	_, _ = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET propagation_state=$2 WHERE route_id=$1", id, propagation)
	if route.TLS == "terminate" {
		phase = "certificate"
		unlockCertificate, e := c.lock(ctx, "certificate:"+route.ZoneID+":"+certificateName)
		if e != nil {
			return e
		}
		defer unlockCertificate()
		var certificate []byte
		var expires *time.Time
		var previousState string
		var previousCA string
		ca := c.certificateAuthority()
		if e = c.Store.Pool.QueryRow(ctx, "SELECT certificate,expires_at,certificate_state,certificate_ca FROM domain_state WHERE route_id=$1", id).Scan(&certificate, &expires, &previousState, &previousCA); e != nil {
			return e
		}
		if len(certificate) == 0 || expires == nil || expires.Before(time.Now().Add(30*24*time.Hour)) || previousCA != ca {
			var sharedID string
			var shared []byte
			var until time.Time
			sharedErr := c.Store.Pool.QueryRow(ctx, "SELECT route_id,certificate,expires_at FROM domain_state WHERE certificate_domain=$1 AND zone_id=$2 AND certificate_ca=$3 AND expires_at>now()+interval '30 days' AND certificate IS NOT NULL LIMIT 1", certificateName, route.ZoneID, ca).Scan(&sharedID, &shared, &until)
			var pemBytes []byte
			if sharedErr == nil {
				pemBytes, e = c.Store.Vault.Open(shared, "certificate:"+sharedID)
			} else {
				_, _ = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET certificate_state='issuing' WHERE route_id=$1", id)
				dnsResource, _ := c.Store.Resource(ctx, (func() string { z, _ := c.Store.Resource(ctx, route.ZoneID); return z.ParentID })())
				secrets, se := c.Store.Secrets(dnsResource)
				if se != nil {
					return se
				}
				if issuer, ok := c.Issuer.(interface {
					ObtainDNS(context.Context, string, string, string, string) ([]byte, time.Time, error)
				}); ok {
					pemBytes, until, e = issuer.ObtainDNS(ctx, certificateName, providerSpec.Provider, secrets["token"], providerSpec.ProxyID)
				} else {
					pemBytes, until, e = c.Issuer.Obtain(ctx, certificateName, providerSpec.Provider, secrets["token"])
				}
			}
			if e != nil {
				_, _ = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET certificate_state=CASE WHEN certificate IS NULL THEN 'failed' ELSE 'renewal_failed' END WHERE route_id=$1", id)
				return e
			}
			sealed, e := c.Store.Vault.Seal(pemBytes, "certificate:"+id)
			if e != nil {
				return e
			}
			if previousState == "failed" || previousState == "renewal_failed" {
				_ = c.Emit(ctx, "certificate.recovered", app.TeamID, id, map[string]any{"expiresAt": until})
			}
			_, e = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET certificate=$2,expires_at=$3,certificate_ca=$4,certificate_state='ready',last_error='' WHERE route_id=$1", id, sealed, until, ca)
			if e != nil {
				return e
			}
		}
	} else {
		_, _ = c.Store.Pool.Exec(ctx, "UPDATE domain_state SET certificate_state='off' WHERE route_id=$1", id)
	}
	phase = "routing"
	return c.syncProxy(ctx, spec.ServerID, nil)
}
func (c *Controller) DomainState(ctx context.Context, id string) (DomainState, error) {
	var d DomainState
	var b []byte
	e := c.Store.Pool.QueryRow(ctx, "SELECT route_id,domain,dns_state,propagation_state,certificate_state,routing_state,last_error,expires_at,records FROM domain_state WHERE route_id=$1", id).Scan(&d.RouteID, &d.Domain, &d.DNS, &d.Propagation, &d.Certificate, &d.Routing, &d.Error, &d.ExpiresAt, &b)
	if e == nil {
		e = json.Unmarshal(b, &d.Records)
		if d.Records == nil {
			d.Records = []ownedRecord{}
		}
	}
	return d, e
}

// RouteStatus exposes initialization and job failures without changing persisted
// DomainState reads used by certificate and deletion reconciliation.
func (c *Controller) RouteStatus(ctx context.Context, resource model.Resource) (DomainState, error) {
	d, err := c.DomainState(ctx, resource.ID)
	missing := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !missing {
		return d, err
	}
	if missing {
		route, e := model.Decode[model.Route](resource)
		if e != nil {
			return d, e
		}
		d = DomainState{RouteID: resource.ID, Domain: route.Domain, DNS: "pending", Propagation: "pending", Certificate: "pending", Routing: "pending", Records: []ownedRecord{}}
		if route.ZoneID == "" {
			d.DNS, d.Propagation = "unmanaged", "unmanaged"
		}
		if route.TLS != "terminate" {
			d.Certificate = "off"
		}
	}
	var sync DomainSync
	err = c.Store.Pool.QueryRow(ctx, `SELECT id,state,attempts,last_error FROM jobs WHERE resource_id=$1 AND kind='domain' ORDER BY created_at DESC,id DESC LIMIT 1`, resource.ID).Scan(&sync.ID, &sync.State, &sync.Attempts, &sync.Error)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return d, err
	}
	if err == nil && sync.State != "done" {
		d.Sync = &sync
		if missing && sync.Error != "" {
			d.Error = sync.Error
		}
		if missing && sync.State == "failed" && d.DNS != "unmanaged" {
			d.DNS = "failed"
		}
	}
	return d, nil
}
func (c *Controller) DeleteDomain(ctx context.Context, id string) error {
	state, e := c.DomainState(ctx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	resource, e := c.Store.Resource(ctx, id)
	if e != nil {
		return e
	}
	route, e := model.Decode[model.Route](resource)
	if e != nil {
		return e
	}
	unlock, e := c.lock(ctx, "dns:"+route.ZoneID+":"+route.Domain)
	if e != nil {
		return e
	}
	defer unlock()
	if e = db.CheckMCPWrite(ctx, c.Store.Pool); e != nil {
		return e
	}
	state, e = c.DomainState(ctx, id)
	if e != nil {
		return e
	}
	var zoneID string
	if e = c.Store.Pool.QueryRow(ctx, "SELECT COALESCE(zone_id,'') FROM domain_state WHERE route_id=$1", id).Scan(&zoneID); e != nil {
		return e
	}
	if zoneID == "" {
		_, e = c.Store.Pool.Exec(ctx, "DELETE FROM domain_state WHERE route_id=$1", id)
		return e
	}
	provider, zone, _, e := c.DNS(ctx, zoneID)
	if e != nil {
		return e
	}
	records, e := provider.Records(ctx, zone.ProviderZoneID)
	if e != nil {
		return e
	}
	for _, owned := range state.Records {
		if !owned.Owned {
			continue
		}
		var shared bool
		if e = c.Store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM domain_state d WHERE route_id<>$1 AND records @> $2::jsonb AND NOT EXISTS(
 SELECT 1 FROM resources other JOIN resources current ON current.id=$1 WHERE other.id=d.route_id AND other.data->>'deleting'='true' AND other.data->>'deletionRoot'=current.data->>'deletionRoot'
))`, id, fmt.Sprintf(`[{"id":%q}]`, owned.ID)).Scan(&shared); e != nil {
			return e
		}
		if shared {
			continue
		}
		for _, record := range records {
			if record.ID == owned.ID {
				if record.Content != owned.Content || record.Name != owned.Name {
					return errors.New("managed DNS record changed externally; refusing to delete it")
				}
				if e = provider.Delete(ctx, zone.ProviderZoneID, owned.ID); e != nil {
					return e
				}
			}
		}
	}
	_, e = c.Store.Pool.Exec(ctx, "DELETE FROM domain_state WHERE route_id=$1", id)
	return e
}
func (c *Controller) syncProxy(ctx context.Context, server string, candidate *model.Release) error {
	unlock, e := c.lock(ctx, "proxy:"+server)
	if e != nil {
		return e
	}
	defer unlock()
	if e = c.mutableResource(ctx, server); e != nil {
		return e
	}
	settings, e := c.proxySettings(ctx, server)
	if e != nil {
		return e
	}
	return c.syncProxyLocked(ctx, server, candidate, settings.Bindings)
}

func (c *Controller) syncProxyLocked(ctx context.Context, server string, candidate *model.Release, overrides proxy.Bindings) error {
	state, err := c.Store.IngressState(ctx, server)
	if err != nil {
		return err
	}
	if state.Mode == "pending" {
		return errors.New("deployment server is waiting for ingress migration")
	}
	return c.syncProxyGeneration(ctx, server, candidate, overrides, state.Mode == "active", nil, nil)
}

type ingressRouteChange struct {
	RouteID   string
	AddressID string
}

func (c *Controller) applyRouteIngress(ctx context.Context, server string, route model.Resource, addressID string) error {
	state, err := c.Store.IngressState(ctx, server)
	if err != nil || state.Mode == "" {
		return err
	}
	if state.Mode != "active" || addressID == "" {
		return errors.New("deployment server or route ingress is not ready")
	}
	unlock, err := c.lock(ctx, "proxy:"+server)
	if err != nil {
		return err
	}
	defer unlock()
	var version int
	var applied string
	err = c.Store.Pool.QueryRow(ctx, `SELECT r.version,COALESCE(d.ingress_address_id,'') FROM resources r
		JOIN domain_state d ON d.route_id=r.id WHERE r.id=$1`, route.ID).Scan(&version, &applied)
	if err != nil {
		return err
	}
	if version != route.Version {
		return errors.New("route changed while syncing ingress; retry with the current version")
	}
	if applied == addressID {
		return nil
	}
	if err = c.mutableResource(ctx, server); err != nil {
		return err
	}
	return c.syncProxyGeneration(ctx, server, nil, nil, true, &ingressRouteChange{route.ID, addressID}, func() error {
		rows, err := c.Store.Pool.Exec(ctx, `UPDATE domain_state d SET ingress_address_id=$2
			FROM (SELECT id FROM resources WHERE id=$1 AND version=$3 FOR UPDATE) r
			WHERE d.route_id=r.id`, route.ID, addressID, route.Version)
		if err == nil && rows.RowsAffected() != 1 {
			return errors.New("route changed while applying ingress")
		}
		return err
	})
}

func (c *Controller) syncProxyGeneration(ctx context.Context, server string, candidate *model.Release, overrides proxy.Bindings, perAddress bool, change *ingressRouteChange, verify func() error) error {
	client, hostResource, e := c.connect(ctx, server)
	if e != nil {
		return e
	}
	defer client.Close()
	host, e := model.Decode[model.Server](hostResource)
	if e != nil {
		return e
	}
	options := proxy.Options{IPv6: host.IPv6 != "", Bindings: overrides}
	addressByID := map[string]string{}
	dashboardAddress := ""
	if perAddress {
		options.Bindings = nil
		options.WebAddresses = []string{}
		interfaces, err := DiscoverIngress(ctx, client)
		if err != nil {
			return err
		}
		present := map[string]bool{}
		for _, item := range interfaces {
			present[item.Address] = true
		}
		registered, err := c.Store.Children(ctx, server, "ingress-address")
		if err != nil {
			return err
		}
		for _, item := range registered {
			info, err := model.Decode[model.IngressAddress](item)
			if err != nil {
				return err
			}
			if present[info.Address] {
				options.WebAddresses = append(options.WebAddresses, info.Address)
				addressByID[item.ID] = info.Address
			}
		}
		state, err := c.Store.IngressState(ctx, server)
		if err != nil {
			return err
		}
		if state.Mode == "pending" && addressByID[state.PrimaryID] == "" {
			return errors.New("the primary public IPv4 is unavailable on the host")
		}
		if c.Local != nil && server == LocalServerID {
			dashboardAddress = proxy.DashboardAddress(host)
			if !present[dashboardAddress] {
				return fmt.Errorf("dashboard public IP %s is not assigned to the host", dashboardAddress)
			}
			if !slices.Contains(options.WebAddresses, dashboardAddress) {
				options.WebAddresses = append(options.WebAddresses, dashboardAddress)
			}
		}
		slices.Sort(options.WebAddresses)
		if change != nil && addressByID[change.AddressID] == "" {
			return errors.New("the selected ingress IP is unavailable on the host")
		}
	}
	rows, e := c.Store.Pool.Query(ctx, `SELECT r.id, COALESCE(c.desired_state,'running')='running', COALESCE(a.status,''),
  COALESCE(a.runtime @> '{"verified":true}'::jsonb, false)
FROM resources r LEFT JOIN app_runtime a ON a.app_id=r.id LEFT JOIN application_control c ON c.app_id=r.id
WHERE r.kind='application' AND r.data->>'serverId'=$1 AND r.data->>'deleting' IS DISTINCT FROM 'true'`, server)
	if e != nil {
		return e
	}
	type application struct {
		id, status               string
		desiredRunning, verified bool
	}
	var apps []application
	for rows.Next() {
		var app application
		if e = rows.Scan(&app.id, &app.desiredRunning, &app.status, &app.verified); e != nil {
			rows.Close()
			return e
		}
		apps = append(apps, app)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	bindings := []proxy.Binding{}
	certs := map[string][]byte{}
	routingStates := map[string]string{}
	authVersions := map[string]int{}
	changeRendered := false
	for _, app := range apps {
		var release model.Release
		missingTargets := "unavailable"
		// Runtime snapshots from before partial reconciliation can retain stale targets during a network error.
		if app.desiredRunning && candidate != nil && candidate.AppID == app.id {
			release = *candidate
			missingTargets = "redeploy_required"
		} else if app.desiredRunning && (app.status == "running" || app.status == "network_error" && app.verified) {
			release, e = c.Store.Active(ctx, app.id)
			if errors.Is(e, pgx.ErrNoRows) {
				continue
			}
			if e != nil {
				return e
			}
			if release.ServerID != server {
				continue
			}
			if app.status == "running" {
				missingTargets = "redeploy_required"
			}
		}
		routes, e := c.Store.Children(ctx, app.id, "route")
		if e != nil {
			return e
		}
		var authProfileIDs []string
		routeSpecs := make([]model.Route, 0, len(routes))
		for _, rr := range routes {
			route, e := model.Decode[model.Route](rr)
			if e != nil {
				return e
			}
			routeSpecs = append(routeSpecs, route)
			for _, rule := range route.AuthRules {
				authProfileIDs = append(authProfileIDs, rule.ProfileID)
			}
		}
		var authProfiles map[string]db.ProxyAuthProfile
		if len(authProfileIDs) > 0 {
			authProfiles, e = c.Store.ProxyAuthProfiles(ctx, app.id, authProfileIDs)
			if e != nil {
				return e
			}
		}
		for i, rr := range routes {
			route := routeSpecs[i]
			service := route.Service
			if service == "" {
				service = "app"
			}
			targets := []model.Target{}
			for _, t := range release.Targets {
				if t.Service == service && t.Port == route.TargetPort {
					targets = append(targets, t)
				}
			}
			// A pending port edit must not discard a healthy retained release's
			// routing target during rollback or a background proxy reconciliation.
			if len(targets) == 0 {
				for _, historical := range release.Routes {
					if historical.ID != rr.ID {
						continue
					}
					old, err := model.Decode[model.Route](historical)
					if err != nil {
						return err
					}
					oldService := old.Service
					if oldService == "" {
						oldService = "app"
					}
					for _, t := range release.Targets {
						if t.Service == oldService && t.Port == old.TargetPort {
							targets = append(targets, t)
						}
					}
					if len(targets) > 0 {
						route.TargetPort = old.TargetPort
						route.Service = oldService
					}
				}
			}
			b := proxy.Binding{ID: strings.ReplaceAll(rr.ID, "-", ""), FrontendID: rr.ID, Route: route, Targets: targets}
			if perAddress {
				var applied string
				err := c.Store.Pool.QueryRow(ctx, "SELECT COALESCE(ingress_address_id,'') FROM domain_state WHERE route_id=$1", rr.ID).Scan(&applied)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if change != nil && rr.ID == change.RouteID {
					applied = change.AddressID
					changeRendered = true
				}
				b.Address = addressByID[applied]
				if b.Address == "" {
					b.Unavailable = true
					routingStates[rr.ID] = "ingress_unavailable"
					if applied == "" {
						routingStates[rr.ID] = "ingress_pending"
					}
					if route.Protocol != "tcp" {
						bindings = append(bindings, b)
					}
					continue
				}
			}
			state := "ready"
			if len(targets) == 0 {
				state = missingTargets
				if route.Protocol == "tcp" {
					routingStates[rr.ID] = state
					continue
				}
			}
			if route.TLS == "terminate" {
				var encrypted []byte
				var expires *time.Time
				e = c.Store.Pool.QueryRow(ctx, "SELECT certificate,expires_at FROM domain_state WHERE route_id=$1", rr.ID).Scan(&encrypted, &expires)
				if e != nil && !errors.Is(e, pgx.ErrNoRows) {
					return e
				}
				if len(encrypted) == 0 || expires == nil || !expires.After(time.Now()) {
					state = "waiting_certificate"
					b.Unavailable = true
				} else {
					plain, e := c.Store.Vault.Open(encrypted, "certificate:"+rr.ID)
					if e != nil {
						return e
					}
					certs[b.ID] = plain
					b.Certificate = true
				}
			}
			if !b.Unavailable && len(b.Targets) > 0 && len(route.AuthRules) > 0 {
				b.AuthProfiles = make(map[string]map[string]string)
				for _, rule := range route.AuthRules {
					if profile, exists := authProfiles[rule.ProfileID]; exists {
						b.AuthProfiles[rule.ProfileID] = profile.Hashes
						authVersions[rule.ProfileID] = profile.Version
					}
				}
			}
			bindings = append(bindings, b)
			routingStates[rr.ID] = state
		}
	}
	firstDashboardBinding := len(bindings)
	if change != nil && !changeRendered {
		return errors.New("the route is no longer available on this server")
	}
	bindings, bootstrap, e := c.dashboardProxy(ctx, server, bindings, certs)
	if e != nil {
		return e
	}
	if c.Local != nil && server == LocalServerID {
		if bootstrap != nil {
			bootstrap.Address = dashboardAddress
		}
		for i := firstDashboardBinding; i < len(bindings); i++ {
			bindings[i].Address = dashboardAddress
		}
		if e = c.dashboardHealth(ctx); e != nil {
			return e
		}
		s, err := c.dashboardSettings(ctx)
		if err != nil {
			return err
		}
		for _, id := range []string{s.RouteID, s.ActiveRouteID} {
			for _, b := range bindings {
				if b.Certificate && b.ID == strings.ReplaceAll(id, "-", "") {
					routingStates[id] = "ready"
				}
			}
		}
	}
	options.Challenge = bootstrap
	config, e := proxy.Render(bindings, options)
	if e != nil {
		return e
	}
	maps, e := proxy.RoutingAssets(bindings, options)
	if e != nil {
		return e
	}
	if e = proxy.ApplyVerified(ctx, client, config, certs, io.Discard, maps, verify); e != nil {
		return e
	}
	if e = c.Store.RecordAppliedAuthProfiles(ctx, server, authVersions); e != nil {
		return e
	}
	for id, state := range routingStates {
		_, _ = c.Store.Pool.Exec(ctx, `UPDATE domain_state SET routing_state=$2,last_error=CASE
			WHEN $2='ingress_unavailable' THEN 'The selected ingress IP is unavailable on the host'
			WHEN $2='ready' THEN '' ELSE last_error END WHERE route_id=$1`, id, state)
	}
	return nil
}
