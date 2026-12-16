package logging

import (
	"regexp"
	"strings"
)

var (
	secretQueryRE = regexp.MustCompile(`(?i)([?&](?:token|uuid|password|passwd|secret|key|auth)=)([^&\s"'<>]+)`)
	secretPairRE  = regexp.MustCompile(`(?i)\b(token|uuid|password|passwd|secret|key|auth)=([^\s&"'<>]+)`)
	bearerRE      = regexp.MustCompile(`(?i)(Bearer\s+)([A-Za-z0-9._~+/=-]+)`)
	uuidRE        = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	schemeURIRE   = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)([^\s"'<>]*)`)
)

var proxySchemes = map[string]bool{
	"vless":     true,
	"vmess":     true,
	"trojan":    true,
	"ss":        true,
	"ssr":       true,
	"hysteria":  true,
	"hysteria2": true,
	"hy2":       true,
	"tuic":      true,
	"socks":     true,
	"socks4":    true,
	"socks5":    true,
	"wireguard": true,
}

// RedactSecrets masks credential-bearing URIs, secret query parameters,
// bearer tokens and UUIDs before a line is written or returned to a client.
func RedactSecrets(s string) string {
	s = secretQueryRE.ReplaceAllString(s, "${1}"+masked)
	s = secretPairRE.ReplaceAllString(s, "${1}="+masked)
	s = bearerRE.ReplaceAllString(s, "${1}"+masked)
	s = uuidRE.ReplaceAllString(s, masked)
	s = schemeURIRE.ReplaceAllStringFunc(s, func(m string) string {
		parts := schemeURIRE.FindStringSubmatch(m)
		if len(parts) != 3 {
			return m
		}
		scheme := strings.ToLower(strings.TrimSuffix(parts[1], "://"))
		// Mask proxy URIs entirely and any URI carrying userinfo.
		if proxySchemes[scheme] || strings.Contains(parts[2], "@") {
			return parts[1] + masked
		}
		return m
	})
	return s
}
