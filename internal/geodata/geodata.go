// Package geodata owns the shared VPN Manager GeoData library. Datasets are
// referenced by routing profiles but are not owned by individual profiles.
package geodata

import (
	"context"
	"crypto/x509"
	"net"
	"net/netip"
	"os"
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
	// DefaultAssetsDir is the shared Xray resource directory. VPN Manager
	// publishes only its verified owned files there and never owns the
	// directory itself.
	DefaultAssetsDir = "/usr/share/xray"
	KindGeoIP        = Kind("geoip")
	KindGeoSite      = Kind("geosite")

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
// writer; dataset files live in AssetsDir, defaulting to the shared Xray
// resource directory /usr/share/xray.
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
		assetsDir = DefaultAssetsDir
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Library{
		store: opts.Store, root: root, assetsDir: assetsDir,
		log: opts.Logger, now: now,
		uploads: map[string]*upload{}, catCache: map[string]categoryCache{},
		geoCache: map[string]geoFileCache{}, downloads: map[string]*downloadStatus{},
		resolveIP: opts.ResolveIP, dialContext: opts.DialContext, tlsRootCAs: opts.TLSRootCAs,
		downloadTime: opts.DownloadTimeout,
	}, nil
}

func (l *Library) Name() string      { return "geodata" }
func (l *Library) AssetsDir() string { return l.assetsDir }

// Start verifies the shared asset directory. It never creates, seeds or
// overwrites GeoData files: missing initial assets stay unavailable until an
// explicit import, upload, Download or approved manual placement provides them.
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
	return nil
}
