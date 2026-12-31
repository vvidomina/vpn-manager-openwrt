package geodata

import (
	"context"
	"net/url"
	"os"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// RegisterURL records a supported HTTPS source. It does not download or claim
// that the dataset is available; only the native Xray updater can refresh an
// existing local file.
func (l *Library) RegisterURL(ctx context.Context, id, name string, kind Kind, sourceName, sourceURL, origin string) (View, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureSystemLocked(); err != nil {
		return View{}, err
	}
	if kind != KindGeoIP && kind != KindGeoSite {
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "kind must be geoip or geosite")
	}
	if err := ValidateSourceURL(sourceURL); err != nil {
		return View{}, err
	}
	if origin == "" {
		origin = OriginUser
	}
	if origin != OriginUser && origin != OriginHAPP && origin != OriginSystem {
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "invalid dataset origin")
	}
	if dl, ok := l.downloads[id]; ok && dl.State == "downloading" {
		return View{}, vmerrors.New(vmerrors.CodeConflict, "geodata.register", "dataset has a download in progress")
	}
	items, err := l.allDatasetsLocked()
	if err != nil {
		return View{}, err
	}
	var existing *Dataset
	user := make([]Dataset, 0, len(items)+1)
	for i := range items {
		if items[i].ID == id {
			d := items[i]
			existing = &d
			continue
		}
		if !items[i].System {
			user = append(user, items[i])
		}
	}
	name = strings.TrimSpace(name)
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		if u, err := url.Parse(sourceURL); err == nil {
			sourceName = u.Hostname()
		}
	}
	if sourceName == "" || len([]rune(sourceName)) > 128 {
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "source name is required and must be at most 128 characters")
	}
	var ds Dataset
	if existing != nil {
		if existing.System {
			return View{}, vmerrors.New(vmerrors.CodeForbidden, "geodata.register", "system-owned dataset sources are pinned and cannot be replaced")
		}
		if existing.Kind != kind {
			return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "dataset kind does not match the target dataset")
		}
		ds = *existing
		if name != "" {
			ds.Name = name
		}
		if ds.Origin == "" || origin != OriginUser {
			ds.Origin = origin
		}
	} else {
		if id == "" {
			id, err = randomID("gd_", 6)
			if err != nil {
				return View{}, vmerrors.Wrap(vmerrors.CodeInternal, "geodata.register", err)
			}
		}
		if !idRE.MatchString(id) {
			return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "invalid dataset id")
		}
		if name == "" {
			return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.register", "dataset name is required")
		}
		ds = Dataset{ID: id, Kind: kind, Name: name, File: OwnedFileName(kind, id), Origin: origin}
		for _, d := range items {
			if d.File == ds.File {
				return View{}, vmerrors.New(vmerrors.CodeConflict, "geodata.register", "dataset file name is already in use")
			}
		}
		if _, statErr := os.Lstat(l.pathForLocked(ds)); statErr == nil {
			return View{}, vmerrors.New(vmerrors.CodeConflict, "geodata.register", "dataset file name already has an unregistered file; refusing to adopt it")
		} else if !os.IsNotExist(statErr) {
			return View{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.register", statErr)
		}
	}
	ds.SourceName = sourceName
	ds.SourceURL = strings.TrimSpace(sourceURL)
	if err := validateDataset(ds); err != nil {
		return View{}, err
	}
	user = append(user, ds)
	if err := l.saveRegistryLocked(user); err != nil {
		return View{}, err
	}
	delete(l.downloads, id)
	return l.viewLocked(ds), nil
}

// ImportLocal is the in-process local .dat import path (including .dat.gz).
func (l *Library) ImportLocal(ctx context.Context, kind Kind, name, datasetID, origin, filename string, data []byte) (View, error) {
	sess, err := l.BeginUpload(ctx, kind, name, datasetID, origin, filename, int64(len(data)))
	if err != nil {
		return View{}, err
	}
	for off := 0; off < len(data); off += MaxChunkBytes {
		end := off + MaxChunkBytes
		if end > len(data) {
			end = len(data)
		}
		if err := l.AppendUpload(ctx, sess.ID, int64(off), data[off:end]); err != nil {
			_ = l.CancelUpload(ctx, sess.ID)
			return View{}, err
		}
	}
	return l.FinishUpload(ctx, sess.ID)
}
