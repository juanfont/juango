// Package clientip resolves the address of the client behind a reverse proxy.
//
// Forwarding headers are believed only when the request's peer is a configured
// trusted proxy. From anyone else X-Forwarded-For is whatever the sender typed, so a
// resolver that reads it unconditionally lets a client choose the address written to
// audit records.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// defaultTrustedProxies is used when no trusted proxies are configured. A reverse
// proxy on the same host is the usual setup, so the only hop entitled to speak about
// the client is the local one.
var defaultTrustedProxies = []string{"127.0.0.0/8", "::1/128"}

// ClientIP resolves the address of the user behind the reverse proxy.
type ClientIP struct {
	trustedNets []*net.IPNet
}

// NewClientIP creates a resolver that believes forwarding headers only from
// trustedProxyCIDRs. An empty list means loopback.
func NewClientIP(trustedProxyCIDRs []string) (*ClientIP, error) {
	if len(trustedProxyCIDRs) == 0 {
		trustedProxyCIDRs = defaultTrustedProxies
	}
	nets, err := parseCIDRs(trustedProxyCIDRs)
	if err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	return &ClientIP{trustedNets: nets}, nil
}

// Of returns the client address of r as a string, or r.RemoteAddr if it
// cannot be parsed.
//
// Forwarding headers are only consulted when the peer is a trusted proxy, and
// then X-Forwarded-For is walked from the right, the end a proxy appends to.
// The leftmost entry is whatever the client chose to send. X-Real-IP is not
// read: a proxy such as nginx passes a client's own X-Real-IP through unless
// configured to overwrite it, and nothing here can tell which.
func (c *ClientIP) Of(r *http.Request) string {
	if ip := c.ip(r); ip != nil {
		return ip.String()
	}
	return r.RemoteAddr
}

// Allowed returns a predicate that is true only for clients inside
// allowedCIDRs, judged by the same rules as Of. An empty list allows nobody.
//
// A CIDR that overlaps a trusted proxy is refused: a request the proxy
// forwards without X-Forwarded-For resolves to the proxy itself, so every
// client on the internet would match.
func (c *ClientIP) Allowed(allowedCIDRs []string) (func(*http.Request) bool, error) {
	allowed, err := parseCIDRs(allowedCIDRs)
	if err != nil {
		return nil, err
	}
	for _, a := range allowed {
		for _, t := range c.trustedNets {
			if a.Contains(t.IP) || t.Contains(a.IP) {
				return nil, fmt.Errorf("%s overlaps trusted proxy %s: through the proxy every client would be allowed", a, t)
			}
		}
	}
	return func(r *http.Request) bool {
		ip := c.ip(r)
		return ip != nil && contains(allowed, ip)
	}, nil
}

// Restrict returns middleware that answers 403 to clients allowed refuses.
func Restrict(allowed func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !allowed(r) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (c *ClientIP) ip(r *http.Request) net.IP {
	peer := peerIP(r)
	if peer == nil || !c.trusted(peer) {
		return peer
	}

	// Every X-Forwarded-For line counts, as one list in the order received. A proxy
	// may add its hop as a line of its own, and then the first line, the only one
	// Header.Get returns, is the client's.
	if forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ","); forwarded != "" {
		hops := strings.Split(forwarded, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(hops[i]))
			if ip == nil {
				// Nothing left of a malformed entry can be trusted.
				break
			}
			if !c.trusted(ip) {
				return ip
			}
		}
		return peer
	}
	return peer
}

func (c *ClientIP) trusted(ip net.IP) bool {
	return contains(c.trustedNets, ip)
}

func contains(nets []*net.IPNet, ip net.IP) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func parseCIDRs(cidrs []string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, cidr := range cidrs {
		_, ipNet, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %s: %w", cidr, err)
		}
		nets = append(nets, ipNet)
	}
	return nets, nil
}

func peerIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return net.ParseIP(strings.TrimSpace(host))
}
