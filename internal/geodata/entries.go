package geodata

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type geoFileCache struct {
	size    int64
	modTime int64
	sites   map[string][]profiles.GeoSiteEntry
	ips     map[string]profiles.GeoIPSet
	err     string
}

func (l *Library) geoDatasetForRefLocked(ref profiles.GeoRef, kind Kind) (Dataset, string, error) {
	items, err := l.allDatasetsLocked()
	if err != nil {
		return Dataset{}, "", err
	}
	var ds Dataset
	found := false
	for _, d := range items {
		if d.ID == ref.DatasetID {
			ds, found = d, true
			break
		}
	}
	if !found {
		return Dataset{}, "", errors.New("dataset does not exist")
	}
	if ds.Kind != kind {
		return Dataset{}, "", fmt.Errorf("dataset %s is not a %s dataset", ds.ID, kind)
	}
	path := l.pathForLocked(ds)
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Dataset{}, "", fmt.Errorf("dataset %s has no local .dat file", ds.ID)
		}
		return Dataset{}, "", fmt.Errorf("dataset %s file cannot be inspected", ds.ID)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return Dataset{}, "", fmt.Errorf("dataset %s local asset is not a regular file", ds.ID)
	}
	if st.Size() > 128*1024*1024 {
		return Dataset{}, "", fmt.Errorf("dataset %s local asset exceeds the 128 MiB parse limit", ds.ID)
	}
	key := path
	cached, ok := l.geoCache[key]
	if !ok || cached.size != st.Size() || cached.modTime != st.ModTime().UnixNano() {
		data, readErr := os.ReadFile(path)
		entry := geoFileCache{size: st.Size(), modTime: st.ModTime().UnixNano()}
		if readErr != nil {
			entry.err = "local file cannot be read"
		} else if kind == KindGeoSite {
			var parseErr error
			entry.sites, parseErr = parseGeoSiteEntries(data)
			if parseErr != nil {
				entry.err = parseErr.Error()
			}
		} else {
			var parseErr error
			entry.ips, parseErr = parseGeoIPEntries(data)
			if parseErr != nil {
				entry.err = parseErr.Error()
			}
		}
		l.geoCache[key] = entry
		cached = entry
	}
	if cached.err != "" {
		return Dataset{}, "", fmt.Errorf("dataset %s: %s", ds.ID, cached.err)
	}
	return ds, path, nil
}

// lookupCategory resolves a requested category key in one parsed dataset map
// with the same case-insensitive (uppercase) semantics as pinned Xray v26.11.9
// ext: code lookup. The requested value is never rewritten; ambiguous
// case-only duplicates are rejected instead of guessed.
func lookupCategory[T any](categories map[string]T, requested string) (value T, found bool, ambiguous bool) {
	var zero T
	requested = strings.TrimSpace(requested)
	if v, ok := categories[requested]; ok {
		return v, true, false
	}
	want := strings.ToUpper(requested)
	matched := ""
	for key, v := range categories {
		if strings.ToUpper(key) != want {
			continue
		}
		if matched != "" && matched != key {
			return zero, false, true
		}
		matched, value = key, v
	}
	if matched == "" {
		return zero, false, false
	}
	return value, true, false
}

// GeoSiteEntries resolves one category of a shared GeoSite dataset using the
// native GeoSite entry types of pinned Xray v26.11.9.
func (l *Library) GeoSiteEntries(ctx context.Context, ref profiles.GeoRef) ([]profiles.GeoSiteEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeTimeout, "geodata.geosite", err)
	}
	_, path, err := l.geoDatasetForRefLocked(ref, KindGeoSite)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeValidation, "geodata.geosite", err.Error())
	}
	cached := l.geoCache[path]
	entries, ok, ambiguous := lookupCategory(cached.sites, ref.Category)
	if ambiguous {
		return nil, vmerrors.New(vmerrors.CodeValidation, "geodata.geosite", fmt.Sprintf("category %q is ambiguous in dataset %s", ref.Category, ref.DatasetID))
	}
	if !ok {
		return nil, vmerrors.New(vmerrors.CodeValidation, "geodata.geosite", fmt.Sprintf("category %q is not in dataset %s", ref.Category, ref.DatasetID))
	}
	return append([]profiles.GeoSiteEntry(nil), entries...), nil
}

// GeoIPPrefixes resolves one category of a shared GeoIP dataset into CIDR
// strings and the native reverse flag from pinned Xray v26.11.9.
func (l *Library) GeoIPPrefixes(ctx context.Context, ref profiles.GeoRef) (profiles.GeoIPSet, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return profiles.GeoIPSet{}, vmerrors.Wrap(vmerrors.CodeTimeout, "geodata.geoip", err)
	}
	_, path, err := l.geoDatasetForRefLocked(ref, KindGeoIP)
	if err != nil {
		return profiles.GeoIPSet{}, vmerrors.New(vmerrors.CodeValidation, "geodata.geoip", err.Error())
	}
	cached := l.geoCache[path]
	set, ok, ambiguous := lookupCategory(cached.ips, ref.Category)
	if ambiguous {
		return profiles.GeoIPSet{}, vmerrors.New(vmerrors.CodeValidation, "geodata.geoip", fmt.Sprintf("category %q is ambiguous in dataset %s", ref.Category, ref.DatasetID))
	}
	if !ok {
		return profiles.GeoIPSet{}, vmerrors.New(vmerrors.CodeValidation, "geodata.geoip", fmt.Sprintf("category %q is not in dataset %s", ref.Category, ref.DatasetID))
	}
	set.Prefixes = append([]string(nil), set.Prefixes...)
	return set, nil
}

func parseGeoSiteEntries(data []byte) (map[string][]profiles.GeoSiteEntry, error) {
	if len(data) == 0 {
		return nil, errors.New("empty geodata file")
	}
	out := map[string][]profiles.GeoSiteEntry{}
	err := walkProto(data, func(field, wire int, _ uint64, body []byte) error {
		if field != 1 || wire != 2 {
			return nil
		}
		var code string
		var entries []profiles.GeoSiteEntry
		if err := walkProto(body, func(f, w int, _ uint64, b []byte) error {
			if f == 1 && w == 2 {
				code = trimCode(string(b))
				return nil
			}
			if f != 2 || w != 2 {
				return nil
			}
			var typ uint64
			var value string
			if err := walkProto(b, func(ff, ww int, vv uint64, bb []byte) error {
				if ff == 1 && ww == 0 {
					typ = vv
				}
				if ff == 2 && ww == 2 {
					value = string(bb)
				}
				return nil
			}); err != nil {
				return err
			}
			entryType := "substr"
			switch typ {
			case 1:
				entryType = "regex"
			case 2:
				entryType = "domain"
			case 3:
				entryType = "full"
			case 0:
			default:
				return fmt.Errorf("unknown GeoSite domain type %d", typ)
			}
			entries = append(entries, profiles.GeoSiteEntry{Type: entryType, Value: value})
			return nil
		}); err != nil {
			return err
		}
		code = trimCode(code)
		if code == "" {
			return errors.New("geodata entry has empty category code")
		}
		if _, exists := out[code]; !exists {
			out[code] = entries
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("geodata file has no geosite categories")
	}
	return out, nil
}

func parseGeoIPEntries(data []byte) (map[string]profiles.GeoIPSet, error) {
	if len(data) == 0 {
		return nil, errors.New("empty geodata file")
	}
	out := map[string]profiles.GeoIPSet{}
	err := walkProto(data, func(field, wire int, _ uint64, body []byte) error {
		if field != 1 || wire != 2 {
			return nil
		}
		var code string
		var set profiles.GeoIPSet
		if err := walkProto(body, func(f, w int, v uint64, b []byte) error {
			switch {
			case f == 1 && w == 2:
				code = trimCode(string(b))
			case f == 3 && w == 0:
				set.Reverse = v != 0
			case f == 2 && w == 2:
				var rawIP []byte
				var bits uint64
				if err := walkProto(b, func(ff, ww int, vv uint64, bb []byte) error {
					if ff == 1 && ww == 2 {
						rawIP = append([]byte(nil), bb...)
					}
					if ff == 2 && ww == 0 {
						bits = vv
					}
					return nil
				}); err != nil {
					return err
				}
				addr, ok := netip.AddrFromSlice(rawIP)
				if !ok {
					return errors.New("malformed GeoIP CIDR address")
				}
				if bits > uint64(addr.BitLen()) {
					return errors.New("malformed GeoIP CIDR prefix length")
				}
				set.Prefixes = append(set.Prefixes, netip.PrefixFrom(addr, int(bits)).Masked().String())
			}
			return nil
		}); err != nil {
			return err
		}
		code = trimCode(code)
		if code == "" {
			return errors.New("geodata entry has empty category code")
		}
		if _, exists := out[code]; !exists {
			out[code] = set
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("geodata file has no geoip categories")
	}
	return out, nil
}
