package backend

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// limiter allows every address a number of actions per hour, which may come all at once.
type limiter struct {
	perHour int
	mu      sync.Mutex
	clients map[netip.Prefix]*rate.Limiter
}

func newLimiter(perHour int) *limiter {
	return &limiter{perHour: perHour, clients: make(map[netip.Prefix]*rate.Limiter)}
}

func (l *limiter) allow(addr netip.Addr) bool {
	// One connection usually has a whole /64 of IPv6 addresses.
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	key, _ := addr.Prefix(bits)

	l.mu.Lock()
	defer l.mu.Unlock()
	client, ok := l.clients[key]
	if !ok {
		client = rate.NewLimiter(rate.Limit(float64(l.perHour)/time.Hour.Seconds()), l.perHour)
		l.clients[key] = client
	}
	return client.Allow()
}

// forget drops the addresses that could do everything again anyway.
func (l *limiter) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, client := range l.clients {
		if client.Tokens() >= float64(l.perHour) {
			delete(l.clients, key)
		}
	}
}

// clientAddr returns the address a request comes from. X-Forwarded-For can be made up, so only what trusted proxies
// added to its end counts.
func (s *Server) clientAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.IPv4Unspecified()
	}
	addr = addr.Unmap().WithZone("")

	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0 && s.isTrustedProxy(addr); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(forwarded[i]))
		if err != nil {
			break
		}
		addr = next.Unmap().WithZone("")
	}
	return addr
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	for _, proxy := range s.Config.Backend.TrustedProxies {
		if proxy.Contains(addr) {
			return true
		}
	}
	return false
}
