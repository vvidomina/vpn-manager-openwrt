package happ

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
)

func datasetIDForSource(kind geodata.Kind, rawURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawURL)))
	return "happ_" + string(kind) + "_" + hex.EncodeToString(sum[:6])
}

// isCanonicalRoscomSource recognizes only the approved RoscomVPN repositories
// and their GitHub raw/jsDelivr mirrors. Any other host needs confirmation.
func isCanonicalRoscomSource(kind geodata.Kind, rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(strings.Trim(u.Path, "/"))
	parts := strings.Split(path, "/")
	repo := "roscomvpn-geoip"
	if kind == geodata.KindGeoSite {
		repo = "roscomvpn-geosite"
	}
	switch host {
	case "github.com", "raw.githubusercontent.com":
		return len(parts) >= 3 && parts[0] == "hydraponique" && parts[1] == repo
	case "cdn.jsdelivr.net":
		return len(parts) >= 4 && parts[0] == "gh" && parts[1] == "hydraponique" &&
			(parts[2] == repo || strings.HasPrefix(parts[2], repo+"@"))
	default:
		return false
	}
}

func buildSource(kind geodata.Kind, rawURL string) (profiles.GeoRef, Source, *FieldReport) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		id := profiles.DefaultGeoIPDatasetID
		label := "GeoIP"
		if kind == geodata.KindGeoSite {
			id = profiles.DefaultGeoSiteDatasetID
			label = "GeoSite"
		}
		return profiles.GeoRef{DatasetID: id}, Source{}, &FieldReport{
			Category: "source", Message: "No source URL; using the shared system " + label + " dataset",
		}
	}
	id := datasetIDForSource(kind, rawURL)
	host := ""
	if u, err := url.Parse(rawURL); err == nil {
		host = u.Hostname()
	}
	label := "GeoIP"
	canonicalName := "RoscomVPN GeoIP"
	field := "Geoipurl"
	if kind == geodata.KindGeoSite {
		label = "GeoSite"
		canonicalName = "RoscomVPN GeoSite"
		field = "Geositeurl"
	}
	src := Source{Kind: string(kind), URL: rawURL, DatasetID: id, Supported: true}
	if err := geodata.ValidateSourceURL(rawURL); err != nil {
		src.Supported = false
		src.RequiresConfirmation = false
		src.SourceName = host
		src.Name = "HAPP " + label + " source"
		src.Message = "Source cannot be registered for Xray's native HTTPS updater: " + err.Error()
		return profiles.GeoRef{DatasetID: id}, src, &FieldReport{
			Field: field, Category: "unsupported", Message: src.URL + ": " + src.Message,
		}
	}
	src.Canonical = isCanonicalRoscomSource(kind, rawURL)
	src.RequiresConfirmation = true
	if src.Canonical {
		src.Name, src.SourceName = canonicalName, "RoscomVPN"
		src.Message = "Recognized canonical RoscomVPN source; explicit user confirmation is required before URL registration. No download occurs automatically."
	} else {
		src.Name = "HAPP " + label + " (" + host + ")"
		src.SourceName = host
		src.Message = "Unknown third-party source; explicit user confirmation is required before registration. No download occurs automatically."
	}
	return profiles.GeoRef{DatasetID: id}, src, &FieldReport{
		Field: field, Category: "source", Message: src.URL + ": " + src.Message,
	}
}
