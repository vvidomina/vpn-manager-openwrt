// Package geodata owns the shared VPN Manager GeoData library. Datasets are
// referenced by routing profiles but are not owned by individual profiles.
package geodata

import (
	"context"
	"crypto/x509"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	RegistryFile   = "geodata.json"
	RegistrySchema = 1
	KindGeoIP      = Kind("geoip")
	KindGeoSite    = Kind("geosite")

	OriginSystem = "system"
	OriginUser   = "user"
	OriginHAPP   = "happ"

	DefaultCron     = "@every 24h"
	DefaultOutbound = "direct"
	MaxUploadBytes  = 64 * 1024 * 1024
	MaxChunkBytes   = 256 * 1024

	// OwnedFilePrefix is the owner-approved namespace prefix for every
	// VPN Manager-created, imported, downloaded or updated GeoData file.
	OwnedFilePrefix = "ovpnmngr_"
)

type Kind string

// OwnedFileName returns the deterministic VPN Manager-owned filename for one
// dataset: ovpnmngr_<kind>_<stable-dataset-id>.dat. The dataset ID is the
// stable identity, so the result is collision-safe and independent of the
// upstream source filename.
func OwnedFileName(kind Kind, id string) string {
	return OwnedFilePrefix + string(kind) + "_" + id + ".dat"
}

// Dataset is persistent dataset metadata. Runtime file observations are not
// stored.
type Dataset struct {
	ID               string `json:"id"`
	Kind             Kind   `json:"kind"`
	Name             string `json:"name"`
	File             string `json:"file"`
	Origin           string `json:"origin"`
	System           bool   `json:"system"`
	SourceName       string `json:"source_name,omitempty"`
	SourceURL        string `json:"source_url,omitempty"`
	ProvenanceURL    string `json:"provenance_url,omitempty"`
	PinnedRevision   string `json:"pinned_revision,omitempty"`
	PinnedCommit     string `json:"pinned_commit,omitempty"`
	License          string `json:"license,omitempty"`
	InitialSHA256    string `json:"initial_sha256,omitempty"`
	ImportedFilename string `json:"imported_filename,omitempty"`
}

// View is the API/UI representation with only locally observable file facts.
type View struct {
	ID               string   `json:"id"`
	Kind             Kind     `json:"kind"`
	Name             string   `json:"name"`
	File             string   `json:"file"`
	Origin           string   `json:"origin"`
	System           bool     `json:"system"`
	SourceName       string   `json:"source_name,omitempty"`
	SourceURL        string   `json:"source_url,omitempty"`
	ProvenanceURL    string   `json:"provenance_url,omitempty"`
	PinnedRevision   string   `json:"pinned_revision,omitempty"`
	PinnedCommit     string   `json:"pinned_commit,omitempty"`
	License          string   `json:"license,omitempty"`
	InitialSHA256    string   `json:"initial_sha256,omitempty"`
	ImportedFilename string   `json:"imported_filename,omitempty"`
	Available        bool     `json:"available"`
	Size             int64    `json:"size,omitempty"`
	ModifiedAt       string   `json:"modified_at,omitempty"`
	Categories       []string `json:"categories"`
	CategoryError    string   `json:"category_error,omitempty"`
	UpdateConfigured bool     `json:"update_configured"`
	DownloadState    string   `json:"download_state,omitempty"`
	DownloadError    string   `json:"download_error,omitempty"`
	Limitation       string   `json:"limitation,omitempty"`
}

type UpdaterAsset struct {
	URL  string `json:"url"`
	File string `json:"file"`
}

type UpdaterInfo struct {
	Cron        string         `json:"cron"`
	Outbound    string         `json:"outbound"`
	Assets      []UpdaterAsset `json:"assets"`
	Limitations []string       `json:"limitations"`
}

type registry struct {
	SchemaVersion int       `json:"schema_version"`
	Datasets      []Dataset `json:"datasets"`
}

type Options struct {
	Store           *storage.Store
	Root            string
	AssetsDir       string
	SeedEmbedded    bool
	Logger          logging.Logger
	Now             func() time.Time
	DownloadTimeout time.Duration
	// ResolveIP, DialContext and TLSRootCAs are optional seams for
	// deterministic GeoData Download tests. Production leaves them nil.
	// TLSRootCAs only supplies trusted roots; TLS certificate and hostname
	// verification stay enabled with the original URL hostname.
	ResolveIP   func(ctx context.Context, host string) ([]netip.Addr, error)
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
	TLSRootCAs  *x509.CertPool
}

type Library struct {
	store     *storage.Store
	root      string
	assetsDir string
	seed      bool
	log       logging.Logger
	now       func() time.Time

	mu           sync.Mutex
	uploads      map[string]*upload
	catCache     map[string]categoryCache
	geoCache     map[string]geoFileCache
	downloads    map[string]*downloadStatus
	resolveIP    func(ctx context.Context, host string) ([]netip.Addr, error)
	dialContext  func(ctx context.Context, network, address string) (net.Conn, error)
	tlsRootCAs   *x509.CertPool
	downloadTime time.Duration

	// saveRegistryHook is an unexported test seam for deterministic
	// registry-publication failure tests. Production leaves it nil.
	saveRegistryHook func([]Dataset) error
}

type categoryCache struct {
	size    int64
	modTime int64
	cats    []string
	err     string
}

type upload struct {
	ID        string
	Kind      Kind
	Name      string
	DatasetID string
	Origin    string
	Filename  string
	TempPath  string
	Size      int64
	MaxBytes  int64
}

// New creates the library. The persistent store remains the only registry
// writer; dataset files live in AssetsDir, defaulting to <root>/geodata.
func New(opts Options) (*Library, error) {
	if opts.Store == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "geodata.new", "storage is not provided")
	}
	root := strings.TrimSpace(opts.Root)
	if root == "" {
		root = opts.Store.Root()
	}
	assetsDir := strings.TrimSpace(opts.AssetsDir)
	if assetsDir == "" {
		assetsDir = filepath.Join(opts.Store.Root(), "geodata")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Library{
		store: opts.Store, root: root, assetsDir: assetsDir, seed: opts.SeedEmbedded,
		log: opts.Logger, now: now,
		uploads: map[string]*upload{}, catCache: map[string]categoryCache{},
		geoCache: map[string]geoFileCache{}, downloads: map[string]*downloadStatus{},
		resolveIP: opts.ResolveIP, dialContext: opts.DialContext, tlsRootCAs: opts.TLSRootCAs,
		downloadTime: opts.DownloadTimeout,
	}, nil
}

func (l *Library) Name() string      { return "geodata" }
func (l *Library) AssetsDir() string { return l.assetsDir }

// Start prepares the owned asset directory and materializes packaged built-ins
// if they are missing. It never overwrites an existing file because the native
// Xray updater may already have replaced it.
func (l *Library) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ensureSystemLocked()
}

func (l *Library) Stop(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, up := range l.uploads {
		_ = os.Remove(up.TempPath)
		delete(l.uploads, id)
	}
	for id, st := range l.downloads {
		if st.TempPath != "" {
			_ = os.Remove(st.TempPath)
		}
		delete(l.downloads, id)
	}
	return nil
}

func (l *Library) ensureSystemLocked() error {
	if err := os.MkdirAll(l.assetsDir, 0o755); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	info, err := os.Lstat(l.assetsDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return vmerrors.New(vmerrors.CodeStorage, "geodata.assets", "asset directory is not a real directory")
	}
	if err := l.migrateLegacyLocked(); err != nil {
		return err
	}
	if !l.seed {
		return nil
	}
	for _, b := range builtinAssets() {
		target := filepath.Join(l.assetsDir, b.File)
		if st, statErr := os.Lstat(target); statErr == nil {
			if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
				return vmerrors.New(vmerrors.CodeStorage, "geodata.assets", "system asset is not a regular file: "+b.File)
			}
			continue
		} else if !os.IsNotExist(statErr) {
			return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", statErr)
		}
		raw, decErr := decodeEmbedded(b)
		if decErr != nil {
			return vmerrors.Wrap(vmerrors.CodeInternal, "geodata.assets", decErr)
		}
		if err := writeAssetAtomic(l.assetsDir, b.File, raw, 0o644); err != nil {
			return err
		}
		if l.log != nil {
			l.log.Info("packaged geodata asset materialized", "dataset", b.ID, "file", b.File, "bytes", len(raw))
		}
	}
	return nil
}

func writeAssetAtomic(dir, name string, data []byte, perm os.FileMode) error {
	target := filepath.Join(dir, name)
	if st, err := os.Lstat(target); err == nil {
		if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return vmerrors.New(vmerrors.CodeForbidden, "geodata.assets", "refusing to replace a non-regular asset")
		}
	} else if !os.IsNotExist(err) {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	tmp, err := os.CreateTemp(dir, ".asset-*.tmp")
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.assets", err)
	}
	cleanup = false
	return nil
}
