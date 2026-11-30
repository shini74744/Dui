package service

import (
	"net"
	"net/netip"
	"sort"
)

type RoutingIPSource struct {
	Family    string `json:"family"`
	Address   string `json:"address"`
	Interface string `json:"interface"`
}

// RoutingIPSources returns addresses assigned in the panel/core network namespace.
func RoutingIPSources() ([]RoutingIPSource, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	sources := []RoutingIPSource{}
	seen := map[netip.Addr]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, err
		}
		for _, raw := range addrs {
			prefix, err := netip.ParsePrefix(raw.String())
			if err != nil {
				continue
			}
			addr := prefix.Addr()
			addr = addr.Unmap()
			if !addr.IsGlobalUnicast() || seen[addr] {
				continue
			}
			seen[addr] = true
			family := "ipv6"
			if addr.Is4() {
				family = "ipv4"
			}
			sources = append(sources, RoutingIPSource{Family: family, Address: addr.String(), Interface: iface.Name})
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Address < sources[j].Address })
	return sources, nil
}
