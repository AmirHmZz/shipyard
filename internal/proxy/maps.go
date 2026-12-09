package proxy

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"shipyard/internal/model"
)

// RoutingMaps is generated alongside the configuration, never edited at runtime.
func RoutingMaps(bindings []Binding) (map[string][]byte, error) {
	return RoutingAssets(bindings, Options{})
}

func RoutingAssets(bindings []Binding, opts Options) (map[string][]byte, error) {
	entries := append([]Binding(nil), bindings...)
	for i := range entries {
		if entries[i].Route.Protocol == "tcp" {
			continue
		}
		domain, err := model.Domain(entries[i].Route.Domain)
		if err != nil {
			return nil, err
		}
		entries[i].Route.Domain = domain
	}
	sort.Slice(entries, func(i, j int) bool {
		if len(entries[i].Route.Domain) != len(entries[j].Route.Domain) {
			return len(entries[i].Route.Domain) > len(entries[j].Route.Domain)
		}
		return entries[i].Route.Domain < entries[j].Route.Domain
	})
	seen := map[string]bool{}
	for _, b := range entries {
		if b.Route.Protocol == "tcp" {
			continue
		}
		if !safeID(b.ID) {
			return nil, errors.New("invalid route ID")
		}
		domain := b.Route.Domain
		if seen[domain] {
			return nil, errors.New("hostname is already assigned")
		}
		seen[domain] = true
	}
	addresses := opts.WebAddresses
	if addresses == nil {
		addresses = []string{""}
	}
	assets := map[string][]byte{}
	for _, address := range addresses {
		renderRoutingAssets(assets, entries, address)
	}
	return assets, nil
}

func renderRoutingAssets(assets map[string][]byte, entries []Binding, address string) {
	var hosts, wildcards, redirects, certificates strings.Builder
	for _, b := range entries {
		if b.Route.Protocol == "tcp" {
			continue
		}
		domain := b.Route.Domain
		selected := address == "" || b.Address == address
		backend := "b_" + b.ID
		if !selected {
			backend = "not_found"
		} else if b.Unavailable {
			backend = "unavailable"
		}
		if strings.HasPrefix(domain, "*.") {
			wildcards.WriteString("^.+\\." + regexp.QuoteMeta(strings.TrimPrefix(domain, "*.")) + "$ " + backend + "\n")
		} else {
			hosts.WriteString(domain + " " + backend + "\n")
		}
		if selected && b.Certificate && !b.Unavailable {
			redirects.WriteString(backend + " 1\n")
			fmt.Fprintf(&certificates, "/usr/local/etc/haproxy/certs/%s.pem %s\n", b.ID, domain)
		}
	}
	assets[webFile(address, "hosts.map")] = []byte(hosts.String())
	assets[webFile(address, "wildcards.map")] = []byte(wildcards.String())
	assets[webFile(address, "redirects.map")] = []byte(redirects.String())
	if address != "" && certificates.Len() > 0 {
		assets[webFile(address, "certificates.list")] = []byte(certificates.String())
	}
}

var perAddressAsset = regexp.MustCompile(`^web_[a-f0-9]{32}-(hosts\.map|wildcards\.map|redirects\.map|certificates\.list)$`)
