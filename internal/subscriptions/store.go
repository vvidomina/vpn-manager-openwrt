package subscriptions

import (
	"encoding/json"
	"os"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// store persists subscriptions.json and servers.json through internal/storage,
// which is the only physical writer. Files with secrets use mode 0600.

type storedSubscriptions struct {
	SchemaVersion int                  `json:"schema_version"`
	Subscriptions []storedSubscription `json:"subscriptions"`
	// LastScheduledRun records the last one-shot run of the cron entry.
	LastScheduledRun int64 `json:"last_scheduled_run,omitempty"`
	// ScheduleAnchor is the first scheduled run of the managed crontab entry.
	// The entry repeats every interval from this instant, so the first run is
	// never earlier than one full interval after auto-update was enabled or its
	// interval changed (REQ-134). It is router local time, like crond.
	ScheduleAnchor int64 `json:"schedule_anchor,omitempty"`
}

type storedSubscription struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	URL        string        `json:"url,omitempty"`
	File       string        `json:"file,omitempty"`
	Restricted bool          `json:"restricted"`
	State      string        `json:"state"`
	Order      int           `json:"order"`
	CreatedAt  int64         `json:"created_at"`
	UpdatedAt  int64         `json:"updated_at,omitempty"`
	LastError  string        `json:"last_error,omitempty"`
	Report     *storedReport `json:"report,omitempty"`
}

type storedReport struct {
	Accepted        int             `json:"accepted"`
	Rejected        int             `json:"rejected"`
	Format          string          `json:"format,omitempty"`
	Candidates      int             `json:"candidates,omitempty"`
	Expanded        int             `json:"expanded,omitempty"`
	Reasons         []string        `json:"reasons,omitempty"`
	Entries         []RejectedEntry `json:"entries,omitempty"`
	Warnings        []string        `json:"warnings,omitempty"`
	IgnoredSections []string        `json:"ignored_sections,omitempty"`
}

type storedServers struct {
	SchemaVersion int            `json:"schema_version"`
	Servers       []storedServer `json:"servers"`
}

type storedServer struct {
	ID                   string `json:"id"`
	SubscriptionID       string `json:"subscription_id"`
	Protocol             string `json:"protocol"`
	Host                 string `json:"host"`
	Port                 int    `json:"port"`
	Transport            string `json:"transport"`
	Security             string `json:"security"`
	SNI                  string `json:"sni,omitempty"`
	Fingerprint          string `json:"fingerprint,omitempty"`
	PublicKey            string `json:"public_key,omitempty"`
	ShortID              string `json:"short_id,omitempty"`
	SpiderX              string `json:"spider_x,omitempty"`
	Flow                 string `json:"flow,omitempty"`
	Path                 string `json:"path,omitempty"`
	HostHeader           string `json:"host_header,omitempty"`
	ServiceName          string `json:"service_name,omitempty"`
	GRPCAuthority        string `json:"grpc_authority,omitempty"`
	GRPCMultiMode        bool   `json:"grpc_multi_mode,omitempty"`
	XHTTPMode            string `json:"xhttp_mode,omitempty"`
	XHTTPExtra           string `json:"xhttp_extra,omitempty"`
	Alpn                 string `json:"alpn,omitempty"`
	KCPMTU               int    `json:"kcp_mtu,omitempty"`
	KCPTTI               int    `json:"kcp_tti,omitempty"`
	KCPUplink            int    `json:"kcp_uplink_capacity,omitempty"`
	KCPDownlink          int    `json:"kcp_downlink_capacity,omitempty"`
	KCPCwnd              int    `json:"kcp_cwnd_multiplier,omitempty"`
	KCPWindow            int    `json:"kcp_max_sending_window,omitempty"`
	Name                 string `json:"name"`
	Order                int    `json:"order"`
	Enabled              bool   `json:"enabled"`
	Restricted           bool   `json:"restricted"`
	FirstSeen            int64  `json:"first_seen,omitempty"`
	LastSeen             int64  `json:"last_seen,omitempty"`
	UUID                 string `json:"uuid,omitempty"`
	Password             string `json:"password,omitempty"`
	Encryption           string `json:"encryption,omitempty"`
	HysteriaAuth         string `json:"hysteria_auth,omitempty"`
	ECHConfigList        string `json:"ech_config_list,omitempty"`
	PinnedPeerCertSHA256 string `json:"pinned_peer_cert_sha256,omitempty"`
}

// dataStore is the storage surface the manager requires. Production uses
// *storage.Store, the only physical writer; tests wrap it to inject a failing
// write and verify the compensating writes. The manager never writes a file
// itself. The outcome is read on every write, because a directory-sync failure
// happens after the file is already replaced (storage.WriteOutcome).
type dataStore interface {
	Read(name string) ([]byte, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
}

// fileWrite is the known effect of one write to one managed file.
type fileWrite struct {
	name string
	// reachedTarget is true when the target file now holds the attempted
	// content, including a replacement whose directory sync failed.
	reachedTarget bool
	// durable is true when the replacement and its directory sync succeeded.
	durable bool
	err     error
}

// skipped reports that no write was attempted.
func (w fileWrite) skipped() bool { return w.name == "" }

// state describes the file for a storage diagnostic. It never contains a
// subscription URL or a credential.
func (w fileWrite) state() string {
	switch {
	case w.err == nil:
		return "published and directory synced"
	case w.reachedTarget:
		return "published, directory sync failed: " + w.err.Error()
	default:
		return "not changed: " + w.err.Error()
	}
}

// candidateBackend adapts the manager's replaceable dataStore to the candidate
// owner. The wrapper is dynamic so test fault injection through fileStore is
// observed by candidate reads and writes as well.
type candidateBackend struct {
	fs *fileStore
}

func (b candidateBackend) Read(name string) ([]byte, error) {
	return b.fs.store.Read(name)
}

func (b candidateBackend) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	return b.fs.store.WriteAtomicOutcome(name, data, perm)
}

// fileStore is the persistent storage adapter. It holds no state of its own.
type fileStore struct {
	store dataStore
}

func (f *fileStore) loadSubscriptions() (storedSubscriptions, error) {
	var doc storedSubscriptions
	ok, err := f.load(SubscriptionsFile, &doc)
	if err != nil {
		return storedSubscriptions{}, err
	}
	if !ok {
		return storedSubscriptions{SchemaVersion: SchemaVersion, Subscriptions: []storedSubscription{}}, nil
	}
	if doc.SchemaVersion != SchemaVersion {
		return storedSubscriptions{}, vmerrors.New(vmerrors.CodeValidation, "subscriptions.load",
			"unsupported subscriptions schema_version")
	}
	if doc.Subscriptions == nil {
		doc.Subscriptions = []storedSubscription{}
	}
	return doc, nil
}

func (f *fileStore) saveSubscriptions(doc storedSubscriptions) fileWrite {
	doc.SchemaVersion = SchemaVersion
	if doc.Subscriptions == nil {
		doc.Subscriptions = []storedSubscription{}
	}
	return f.save(SubscriptionsFile, doc)
}

func (f *fileStore) loadServers() ([]storedServer, error) {
	var doc storedServers
	ok, err := f.load(ServersFile, &doc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []storedServer{}, nil
	}
	if doc.SchemaVersion != SchemaVersion {
		return nil, vmerrors.New(vmerrors.CodeValidation, "servers.load",
			"unsupported servers schema_version")
	}
	if doc.Servers == nil {
		doc.Servers = []storedServer{}
	}
	return doc.Servers, nil
}

func (f *fileStore) saveServers(servers []storedServer) fileWrite {
	if servers == nil {
		servers = []storedServer{}
	}
	return f.save(ServersFile, storedServers{SchemaVersion: SchemaVersion, Servers: servers})
}

func (f *fileStore) load(name string, out any) (bool, error) {
	data, err := f.store.Read(name)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, vmerrors.Wrap(vmerrors.CodeStorage, "storage.parse", err)
	}
	return true, nil
}

func (f *fileStore) save(name string, doc any) fileWrite {
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fileWrite{name: name, err: vmerrors.Wrap(vmerrors.CodeInternal, "storage.marshal", err)}
	}
	return f.write(name, append(body, '\n'))
}

// write publishes one file and records what the storage actually did.
func (f *fileStore) write(name string, body []byte) fileWrite {
	outcome, err := f.store.WriteAtomicOutcome(name, body, storage.FileMode)
	return fileWrite{
		name:          name,
		reachedTarget: outcome.Published(),
		durable:       err == nil,
		err:           err,
	}
}

// loadSettings reads the working settings document. A missing file is an
// error: bootstrap always publishes settings.json before the daemon starts.
func (f *fileStore) loadSettings() (config.Config, error) {
	cfg, found, err := config.Load(f.store, SettingsFile)
	if err != nil {
		return config.Config{}, err
	}
	if !found {
		return config.Config{}, vmerrors.New(vmerrors.CodeNotFound, "subscriptions.settings",
			"settings.json is missing")
	}
	return cfg, nil
}

func (f *fileStore) saveSettings(cfg config.Config) fileWrite {
	body, err := config.Marshal(cfg)
	if err != nil {
		return fileWrite{name: SettingsFile, err: err}
	}
	return f.write(SettingsFile, body)
}
