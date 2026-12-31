package geodata

import (
	"embed"
	"fmt"
)

const (
	// Pinned upstream release used for the initial packaged assets.
	UpstreamRepository = "https://github.com/XTLS/Xray-rules-dat"
	PinnedRelease      = "20261230232635"
	PinnedCommit       = "0f8082e3b11bbe8ee65f26de86cbd2e0d510c983"
	// Runtime native-updater defaults point at canonical releases. The build
	// input itself is pinned to PinnedRelease and its artifact hashes.
	DefaultGeoIPUpdateURL   = "https://github.com/XTLS/Xray-rules-dat/releases/latest/download/geoip-lite.dat.gz"
	DefaultGeoSiteUpdateURL = "https://github.com/XTLS/Xray-rules-dat/releases/latest/download/geosite.dat.gz"
)

//go:embed assets/notices/*
var noticeFS embed.FS

type builtinAsset struct {
	ID         string
	Kind       Kind
	Name       string
	File       string
	UpdateURL  string
	Provenance string
	License    string
	RawSHA256  string
}

func builtinAssets() []builtinAsset {
	return []builtinAsset{
		{
			ID: "system_geoip", Kind: KindGeoIP,
			Name: "XTLS Xray-rules-dat GeoIP Lite", File: OwnedFileName(KindGeoIP, "system_geoip"),
			UpdateURL:  DefaultGeoIPUpdateURL,
			Provenance: UpstreamRepository + "/releases/tag/" + PinnedRelease,
			License:    "GPL-3.0 (XTLS/Xray-rules-dat); GeoIP data based on IPinfo Lite (CC BY-SA 4.0 attribution required)",
			RawSHA256:  "f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3",
		},
		{
			ID: "system_geosite", Kind: KindGeoSite,
			Name: "XTLS Xray-rules-dat GeoSite Standard", File: OwnedFileName(KindGeoSite, "system_geosite"),
			UpdateURL:  DefaultGeoSiteUpdateURL,
			Provenance: UpstreamRepository + "/releases/tag/" + PinnedRelease,
			License:    "GPL-3.0; GeoSite encoder MIT / V2Ray inherited MIT (see embedded notices)",
			RawSHA256:  "e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46",
		},
	}
}

// NoticeFiles returns the embedded license/attribution notice names.
func NoticeFiles() []string {
	return []string{"ATTRIBUTION.txt", "GPL-3.0.txt", "GeoSite-MIT.txt", "GeoSite-inherit-MIT.txt"}
}

// NoticeText returns one embedded upstream notice.
func NoticeText(name string) (string, error) {
	for _, known := range NoticeFiles() {
		if name == known {
			b, err := noticeFS.ReadFile("assets/notices/" + name)
			if err != nil {
				return "", err
			}
			return string(b), nil
		}
	}
	return "", fmt.Errorf("unknown notice")
}
