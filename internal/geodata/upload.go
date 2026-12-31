package geodata

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type UploadSession struct {
	ID            string `json:"id"`
	Kind          Kind   `json:"kind"`
	Name          string `json:"name"`
	DatasetID     string `json:"dataset_id"`
	Origin        string `json:"origin,omitempty"`
	Filename      string `json:"filename"`
	TotalBytes    int64  `json:"total_bytes"`
	MaxChunkBytes int    `json:"max_chunk_bytes"`
}

func randomID(prefix string, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(buf), nil
}

func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, name)
	name = strings.TrimLeft(name, ".")
	if len(name) > 128 {
		name = name[len(name)-128:]
	}
	if name == "" {
		name = "import.dat"
	}
	return name
}

// BeginUpload reserves a dataset file for chunked local .dat import. No
// registry entry or reusable file changes until FinishUpload validates it.
func (l *Library) BeginUpload(ctx context.Context, kind Kind, name, datasetID, origin, filename string, totalBytes int64) (UploadSession, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureSystemLocked(); err != nil {
		return UploadSession{}, err
	}
	if kind != KindGeoIP && kind != KindGeoSite {
		return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "kind must be geoip or geosite")
	}
	if totalBytes <= 0 || totalBytes > MaxUploadBytes {
		return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "file is empty or exceeds the 64 MiB limit")
	}
	if origin == "" {
		origin = OriginUser
	}
	if origin != OriginUser && origin != OriginHAPP && origin != OriginSystem {
		return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "invalid dataset origin")
	}
	items, err := l.allDatasetsLocked()
	if err != nil {
		return UploadSession{}, err
	}
	var existing *Dataset
	for i := range items {
		if items[i].ID == datasetID {
			d := items[i]
			existing = &d
			break
		}
	}
	filename = sanitizeFilename(filename)
	name = strings.TrimSpace(name)
	if existing != nil {
		if existing.System {
			return UploadSession{}, vmerrors.New(vmerrors.CodeForbidden, "geodata.upload", "system-owned datasets cannot be replaced by local import")
		}
		if existing.Kind != kind {
			return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "dataset kind does not match the target dataset")
		}
		datasetID = existing.ID
		if name == "" {
			name = existing.Name
		}
	} else {
		if datasetID == "" {
			for {
				id, err := randomID("gd_", 6)
				if err != nil {
					return UploadSession{}, vmerrors.Wrap(vmerrors.CodeInternal, "geodata.upload", err)
				}
				datasetID = id
				break
			}
		}
		if !idRE.MatchString(datasetID) {
			return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "invalid dataset id")
		}
		base := strings.TrimSuffix(filename, ".dat")
		if name == "" {
			name = base
		}
		if strings.TrimSpace(name) == "" {
			return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "dataset name is required")
		}
		if len([]rune(name)) > 128 {
			return UploadSession{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "dataset name is too long")
		}
	}
	upID, err := randomID("upl_", 8)
	if err != nil {
		return UploadSession{}, vmerrors.Wrap(vmerrors.CodeInternal, "geodata.upload", err)
	}
	tmp, err := os.CreateTemp(l.assetsDir, ".import-*.tmp")
	if err != nil {
		return UploadSession{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return UploadSession{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	l.uploads[upID] = &upload{
		ID: upID, Kind: kind, Name: name, DatasetID: datasetID, Origin: origin,
		Filename: filename, TempPath: tmpPath, MaxBytes: totalBytes, Size: 0,
	}
	return UploadSession{
		ID: upID, Kind: kind, Name: name, DatasetID: datasetID, Origin: origin,
		Filename: filename, TotalBytes: totalBytes, MaxChunkBytes: MaxChunkBytes,
	}, nil
}

func (l *Library) AppendUpload(ctx context.Context, id string, offset int64, data []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	up, ok := l.uploads[id]
	if !ok {
		return vmerrors.New(vmerrors.CodeNotFound, "geodata.upload", "upload session not found")
	}
	if offset != up.Size {
		return vmerrors.New(vmerrors.CodeConflict, "geodata.upload", "upload chunk offset does not match the current size")
	}
	if len(data) == 0 || len(data) > MaxChunkBytes {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "upload chunk is empty or too large")
	}
	if up.Size+int64(len(data)) > up.MaxBytes || up.Size+int64(len(data)) > MaxUploadBytes {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "upload exceeds the declared file size")
	}
	f, err := os.OpenFile(up.TempPath, os.O_WRONLY, 0o600)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	if _, err := f.WriteAt(data, offset); err != nil {
		_ = f.Close()
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	if err := f.Close(); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	up.Size += int64(len(data))
	return nil
}

func (l *Library) CancelUpload(ctx context.Context, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	up, ok := l.uploads[id]
	if !ok {
		return vmerrors.New(vmerrors.CodeNotFound, "geodata.upload", "upload session not found")
	}
	_ = os.Remove(up.TempPath)
	delete(l.uploads, id)
	return nil
}

// normalizeGeoData applies the shared validation and decompression path. It
// returns the raw .dat bytes that Xray can actually read; .dat.gz input is
// decompressed before atomic publication.
func normalizeGeoData(kind Kind, data []byte) ([]byte, []string, error) {
	raw := data
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, nil, fmt.Errorf("invalid gzip data: %w", err)
		}
		defer zr.Close()
		decompressed, err := io.ReadAll(io.LimitReader(zr, 128*1024*1024+1))
		if err != nil {
			return nil, nil, fmt.Errorf("invalid gzip data: %w", err)
		}
		if len(decompressed) > 128*1024*1024 {
			return nil, nil, fmt.Errorf("decompressed geodata exceeds 128 MiB")
		}
		raw = decompressed
	}
	cats, err := parseCategories(kind, raw)
	if err != nil {
		return nil, nil, err
	}
	return raw, cats, nil
}

func decompressAndParse(kind Kind, data []byte) ([]string, error) {
	_, cats, err := normalizeGeoData(kind, data)
	return cats, err
}

// FinishUpload validates the completed .dat (including .dat.gz) and commits the
// file and registry entry. A validation failure leaves the library unchanged.
func (l *Library) FinishUpload(ctx context.Context, id string) (View, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	up, ok := l.uploads[id]
	if !ok {
		return View{}, vmerrors.New(vmerrors.CodeNotFound, "geodata.upload", "upload session not found")
	}
	removeTemp := func() {
		_ = os.Remove(up.TempPath)
		delete(l.uploads, id)
	}
	if up.Size != up.MaxBytes {
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", "upload is incomplete")
	}
	data, err := os.ReadFile(up.TempPath)
	if err != nil {
		removeTemp()
		return View{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	raw, _, err := normalizeGeoData(up.Kind, data)
	if err != nil {
		removeTemp()
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.upload", err.Error())
	}
	if err := os.WriteFile(up.TempPath, raw, 0o600); err != nil {
		removeTemp()
		return View{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	ds, err := l.publishUploadLocked(up)
	if err != nil {
		removeTemp()
		return View{}, err
	}
	delete(l.uploads, id)
	return l.viewLocked(ds), nil
}

// publishUploadLocked atomically replaces or creates the dataset file after its
// raw content was validated. On any failure the previous file and registry
// remain in place.
func (l *Library) publishUploadLocked(up *upload) (Dataset, error) {
	items, err := l.allDatasetsLocked()
	if err != nil {
		return Dataset{}, err
	}
	var existing *Dataset
	user := make([]Dataset, 0, len(items)+1)
	for i := range items {
		if items[i].ID == up.DatasetID {
			d := items[i]
			existing = &d
			continue
		}
		if !items[i].System {
			user = append(user, items[i])
		}
	}
	var ds Dataset
	if existing != nil {
		if existing.System {
			return Dataset{}, vmerrors.New(vmerrors.CodeForbidden, "geodata.upload", "system-owned datasets cannot be replaced by local import")
		}
		ds = *existing
		if up.Name != "" {
			ds.Name = up.Name
		}
		ds.ImportedFilename = up.Filename
	} else {
		ds = Dataset{
			ID: up.DatasetID, Kind: up.Kind, Name: up.Name, File: OwnedFileName(up.Kind, up.DatasetID),
			Origin: up.Origin, ImportedFilename: up.Filename,
		}
		for _, d := range items {
			if d.File == ds.File {
				return Dataset{}, vmerrors.New(vmerrors.CodeConflict, "geodata.upload", "dataset file name is already in use")
			}
		}
	}
	if err := validateDataset(ds); err != nil {
		return Dataset{}, err
	}
	user = append(user, ds)
	target := l.pathForLocked(ds)
	backup := ""
	if st, statErr := os.Lstat(target); statErr == nil {
		if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return Dataset{}, vmerrors.New(vmerrors.CodeForbidden, "geodata.upload", "target asset is not a regular file")
		}
		if existing == nil {
			return Dataset{}, vmerrors.New(vmerrors.CodeConflict, "geodata.upload", "target asset already exists and is not in the registry; refusing to overwrite it")
		}
		backup = target + ".previous"
		if _, bErr := os.Lstat(backup); bErr == nil {
			return Dataset{}, vmerrors.New(vmerrors.CodeConflict, "geodata.upload", "replacement backup already exists; preserving it and refusing replacement")
		} else if !os.IsNotExist(bErr) {
			return Dataset{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", bErr)
		}
		if err := os.Rename(target, backup); err != nil {
			return Dataset{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
		}
	} else if !os.IsNotExist(statErr) {
		return Dataset{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", statErr)
	}
	if err := os.Rename(up.TempPath, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return Dataset{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.upload", err)
	}
	if err := l.saveRegistryLocked(user); err != nil {
		_ = os.Remove(target)
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return Dataset{}, err
	}
	if backup != "" {
		_ = os.Remove(backup)
	}
	delete(l.catCache, target)
	delete(l.geoCache, target)
	return ds, nil
}
