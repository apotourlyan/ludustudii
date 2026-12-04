package httpkit

import (
	"net/http"
	"net/netip"
)

// ClientNetwork returns the key that rate limits count r's client by (ADRs
// 0048 and 0052): the connection's address without its port, keyed by
// network. An IPv4 address is the key as it is, such as "192.0.2.1". An IPv6
// address is keyed by its /64 network, such as "2001:db8:1:2::/64", since
// a client can send from any address of its /64. An IPv4-mapped IPv6 address
// counts as the IPv4 address it maps, and a zone is dropped. A RemoteAddr
// that doesn't parse is returned as is. Headers such as X-Forwarded-For are
// ignored: anyone can forge them, and no proxy is trusted.
func ClientNetwork(r *http.Request) string {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	addr := ap.Addr().Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, 64).Masked().String()
}
