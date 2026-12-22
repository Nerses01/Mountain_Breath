package api

import (
	"net/http"
	"net/netip"
)

// clientAddr answers "which visitor sent this?" — a harder question than it
// looks, because there are two candidate answers and each has a flaw:
//
//   - r.RemoteAddr is the other end of the TCP connection. It cannot be
//     faked, but it names only the LAST hop. Behind nginx that is nginx, for
//     every visitor alike.
//   - X-Real-IP is what nginx says the visitor's address is. It names the
//     right party, but it is only text in a request, and anyone can send it.
//
// So the header is believed only when the connection itself comes from one of
// our own proxies (MB_TRUSTED_PROXIES). From anywhere else it is a claim by a
// stranger about themselves, and is ignored. With no proxies configured,
// nobody is believed, which is the right default for a directly reached API.
//
// X-Real-IP and not X-Forwarded-For, on purpose: nginx REPLACES the first
// with a single address and APPENDS to the second, so the beginning of an
// X-Forwarded-For list is still whatever the visitor typed.
//
// The zero Addr (IsValid() == false) comes back if RemoteAddr does not parse.
func (s *Server) clientAddr(r *http.Request) netip.Addr {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	// Unmap turns ::ffff:172.18.0.4 — an IPv4 peer seen through an IPv6
	// socket — back into 172.18.0.4, or no IPv4 range would ever match it.
	addr := peer.Addr().Unmap()
	if !s.isTrustedProxy(addr) {
		return addr
	}
	claimed, err := netip.ParseAddr(r.Header.Get("X-Real-IP"))
	if err != nil {
		return addr // our proxy sent nothing usable: the peer is all we know
	}
	return claimed.Unmap()
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	for _, p := range s.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// addrBucket is the unit the rate limiter counts by. For IPv4 that is the
// address. For IPv6 it is the /64 network: a home connection is normally
// handed a whole /64, so one person holds 2^64 addresses, and a limit per
// single address would be no limit at all.
func addrBucket(addr netip.Addr) string {
	if addr.Is6() {
		// The only error is a prefix length out of range; 64 never is.
		if network, err := addr.WithZone("").Prefix(64); err == nil {
			return network.String()
		}
	}
	// The zero Addr prints as "invalid IP": callers we cannot identify share
	// one budget, so the limiter fails closed rather than open.
	return addr.String()
}
