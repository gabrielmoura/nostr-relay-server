package http

import (
	"net"
	"strings"
)

const (
	networkOriginClearnet  = "clearnet"
	networkOriginTor       = "tor"
	networkOriginI2P       = "i2p"
	networkOriginYggdrasil = "yggdrasil"
	networkOriginUnknown   = "unknown"
)

// ClassifyNetworkOrigin identifies whether an incoming WebSocket connection
// arrived via Tor (.onion), I2P (.i2p), Yggdrasil (200::/7), or clearnet.
// X-Forwarded-Host is consulted only when the immediate proxy peer is trusted.
func ClassifyNetworkOrigin(host, forwardedHost string, trustedProxy bool, remoteIP string) string {
	candidates := make([]string, 0, 2)
	if trustedProxy {
		if normalized := normalizeRequestHost(forwardedHost); normalized != "" {
			candidates = append(candidates, normalized)
		}
	}
	if normalized := normalizeRequestHost(host); normalized != "" {
		candidates = append(candidates, normalized)
	}

	for _, candidate := range candidates {
		switch {
		case strings.HasSuffix(candidate, ".onion"):
			return networkOriginTor
		case strings.HasSuffix(candidate, ".i2p"):
			return networkOriginI2P
		case isYggdrasilHostOrIP(candidate):
			return networkOriginYggdrasil
		}
	}

	normalizedIP := normalizeRequestHost(remoteIP)
	if isYggdrasilHostOrIP(normalizedIP) {
		return networkOriginYggdrasil
	}
	if len(candidates) > 0 || normalizedIP != "" {
		return networkOriginClearnet
	}
	return networkOriginUnknown
}

func normalizeRequestHost(raw string) string {
	if raw == "" {
		return ""
	}
	first := strings.TrimSpace(strings.Split(raw, ",")[0])
	if first == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(first); err == nil {
		first = host
	}
	first = strings.TrimPrefix(first, "[")
	first = strings.TrimSuffix(first, "]")
	first = strings.TrimSuffix(first, ".")
	return strings.ToLower(strings.TrimSpace(first))
}

func isYggdrasilHostOrIP(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil || ip.To4() != nil {
		return false
	}
	ip16 := ip.To16()
	return len(ip16) == net.IPv6len && (ip16[0]&0xfe) == 0x02
}
