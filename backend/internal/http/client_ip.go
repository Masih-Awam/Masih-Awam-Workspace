package httpapi

import (
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func parseTrustedProxyNets(entries []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, raw := range entries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			if _, network, err := net.ParseCIDR(raw); err == nil {
				nets = append(nets, network)
			}
			continue
		}
		ip := net.ParseIP(raw)
		if ip == nil {
			continue
		}
		bits := 128
		if ip.To4() != nil {
			ip = ip.To4()
			bits = 32
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return nets
}

func (s *server) isTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, network := range s.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *server) remoteIP(c *fiber.Ctx) net.IP {
	if c == nil || c.Context() == nil {
		return nil
	}
	return c.Context().RemoteIP()
}

// clientIP resolves the effective client address. X-Forwarded-For is consulted only
// when the direct peer is an explicitly configured trusted proxy; otherwise headers
// supplied by clients are ignored.
func (s *server) clientIP(c *fiber.Ctx) string {
	remote := s.remoteIP(c)
	if remote == nil {
		if c == nil {
			return ""
		}
		return c.IP()
	}
	remoteStr := remote.String()
	if !s.isTrustedProxy(remote) {
		return remoteStr
	}
	xff := c.Get("X-Forwarded-For")
	if strings.TrimSpace(xff) == "" {
		return remoteStr
	}
	parts := strings.Split(xff, ",")
	lastTrusted := ""
	for i := len(parts) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(parts[i]))
		if ip == nil {
			return remoteStr
		}
		if s.isTrustedProxy(ip) {
			lastTrusted = ip.String()
			continue
		}
		return ip.String()
	}
	if lastTrusted != "" {
		return lastTrusted
	}
	return remoteStr
}
