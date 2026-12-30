package provider

import (
	"net/netip"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Talos reports a flat list without a primary NIC. Never guess between multiple IPv4s.
func guestIPv4(power string, addresses []string) types.String {
	var selected netip.Addr
	if power == "running" {
		for _, text := range addresses {
			prefix, err := netip.ParsePrefix(text)
			addr := prefix.Addr()
			if err != nil || !addr.Is4() || !addr.IsGlobalUnicast() || addr.As4()[0] == 0 {
				continue
			}
			if selected.IsValid() && selected != addr {
				return types.StringNull()
			}
			selected = addr
		}
	}
	if !selected.IsValid() {
		return types.StringNull()
	}
	return types.StringValue(selected.String())
}
