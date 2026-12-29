package subscriptions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Download bounds. A subscription is small, so both the operation and the body
// are strictly bounded.
const (
	defaultDownloadTimeout = 20 * time.Second
	maxRedirects           = 3
	// DefaultCrontabPath is the standard OpenWrt crontab updated by the
	// approved crond mechanism. Only the marked auto-update line is touched.
	DefaultCrontabPath = "/etc/crontabs/root"
	// DefaultBinaryPath is the daemon path used by the cron line.
	DefaultBinaryPath = "/usr/bin/vpnmand"
	cronMarker        = "# vpnmanager-autoupdate"
)

// AutoUpdate is the public auto-update view. The schedule itself is not shown
// in the UI.
type AutoUpdate struct {
	Enabled       bool
	IntervalHours int
	LastRun       time.Time
	NextRun       time.Time
}

// Options configures the Manager.
type Options struct {
	Store       *storage.Store
	Candidate   *config.CandidateStore
	Logger      logging.Logger
	Now         func() time.Time
	HTTPClient  *http.Client
	CrontabPath string
	BinaryPath  string
	// ConfigPath is the exact settings file path of the daemon (-config). The
	// scheduled one-shot command receives it so crond selects the same
	// persistent root, candidate document and candidate lock as the daemon.
	// When empty, the settings file inside the store root is used.
	ConfigPath string
	// LockDir and LogDir are the daemon's resolved -lock-dir and -log-dir
	// overrides. They are propagated to the scheduled command so the one-shot
	// process shares the same subscription lock and application log.
	LockDir  string
	LogDir   string
	LockPath string
	// OnServerSetReplaced reconciles server-to-profile assignments after a new
	// server set is published or a subscription is removed. The hook owns the
	// assignments file; the subscription manager never writes it. A nil hook
	// disables reconciliation.
	OnServerSetReplaced func(ctx context.Context, serverIDs []string) error
}

// Manager implements the Subscription Manager and the server registry. It is
// registered as a core component so the cron line is kept in sync on start.
type Manager struct {
	fs          *fileStore
	candidates  *config.CandidateStore
	log         logging.Logger
	now         func() time.Time
	client      *http.Client
	crontabPath string
	binaryPath  string
	configPath  string
	lockDir     string
	logDir      string
	lockPath    string
	onServers   func(ctx context.Context, serverIDs []string) error
	mu          sync.Mutex
	previewMu   sync.Mutex
	previews    map[string]stagedPreview
}

// New creates the manager. The storage must be the initialized persistent
// store; the manager never creates its own writer.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.new", "storage is not provided")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	client := opts.HTTPClient
	if client == nil {
		client = newHTTPClient(defaultDownloadTimeout)
	}
	crontabPath := opts.CrontabPath
	if crontabPath == "" {
		crontabPath = DefaultCrontabPath
	}
	binaryPath := opts.BinaryPath
	if binaryPath == "" {
		binaryPath = DefaultBinaryPath
	}
	configPath := strings.TrimSpace(opts.ConfigPath)
	if configPath == "" {
		configPath = filepath.Join(opts.Store.Root(), SettingsFile)
	}
	if !filepath.IsAbs(configPath) {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.new",
			"config path must be an absolute path")
	}
	for _, p := range []struct {
		flag string
		path string
	}{
		{"binary path", binaryPath},
		{"config path", configPath},
		{"-lock-dir", opts.LockDir},
		{"-log-dir", opts.LogDir},
	} {
		if strings.ContainsAny(p.path, "\r\n") {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.new",
				p.flag+" cannot contain a line break")
		}
		if p.path != "" && p.flag != "binary path" && p.flag != "config path" && !filepath.IsAbs(p.path) {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.new",
				p.flag+" must be an absolute path")
		}
	}
	fs := &fileStore{store: opts.Store}
	candidateStore := opts.Candidate
	if candidateStore == nil {
		candidateStore = config.NewCandidateStore(candidateBackend{fs: fs}, opts.Store.Root())
	}
	return &Manager{
		fs:          fs,
		candidates:  candidateStore,
		log:         opts.Logger,
		now:         now,
		client:      client,
		crontabPath: crontabPath,
		binaryPath:  binaryPath,
		configPath:  configPath,
		lockDir:     opts.LockDir,
		logDir:      opts.LogDir,
		lockPath:    opts.LockPath,
		onServers:   opts.OnServerSetReplaced,
		previews:    map[string]stagedPreview{},
	}, nil
}

// Redirect failures. The values carry no URL: a subscription URL may contain a
// provider token in its path or query string.
var (
	errTooManyRedirects    = errors.New("too many redirects")
	errUnsupportedRedirect = errors.New("unsupported redirect scheme")
	errInsecureRedirect    = errors.New("insecure redirect refused")
)

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: checkRedirect}
}

// checkRedirect applies the approved source policy to every redirect: only
// http and https are followed, a chain is bounded, and an HTTPS source is never
// downgraded to HTTP.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errTooManyRedirects
	}
	switch req.URL.Scheme {
	case "https":
		return nil
	case "http":
		if len(via) > 0 && via[0].URL.Scheme == "https" {
			return errInsecureRedirect
		}
		return nil
	default:
		return errUnsupportedRedirect
	}
}

// Name implements core.Component.
func (*Manager) Name() string { return "subscriptions" }

// Start keeps the cron entry consistent with the saved auto-update setting.
// The persisted first-run anchor is reused, so a restart or a reboot neither
// moves the schedule nor triggers an immediate update. A cron error is
// reported and does not stop the daemon.
func (m *Manager) Start(ctx context.Context) error {
	cfg, err := m.fs.loadSettings()
	if err != nil {
		return nil
	}
	policy := cfg.Subscription.Autoupdate
	if !policy.Enabled {
		if err := m.syncCron(policy, time.Time{}); err != nil {
			m.warn("subscription auto-update cron entry not synchronized", err)
		}
		return nil
	}
	anchor, err := m.ensureAnchor(policy)
	if err != nil {
		m.warn("subscription auto-update schedule not restored", err)
		return nil
	}
	if err := m.syncCron(policy, anchor); err != nil {
		m.warn("subscription auto-update cron entry not synchronized", err)
	}
	return nil
}

// anchorFrom reads the stored schedule anchor in the daemon's local time. crond
// matches wall-clock fields, so the schedule must be derived in that zone; the
// stored value itself is transport-neutral Unix milliseconds.
func (m *Manager) anchorFrom(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.Unix(0, ms*int64(time.Millisecond)).In(m.now().Location())
}

// ensureAnchor returns the persisted first-run anchor. An enabled policy without
// an anchor (state written by an earlier build) is anchored one full interval
// from now, so neither a restart nor a reboot can cause an earlier run.
func (m *Manager) ensureAnchor(policy config.Autoupdate) (time.Time, error) {
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return time.Time{}, err
	}
	anchor := m.anchorFrom(doc.ScheduleAnchor)
	if !anchor.IsZero() {
		return anchor, nil
	}
	anchor = firstRun(m.now(), policy.IntervalHours)
	doc.ScheduleAnchor = unixMilli(anchor)
	if w := m.fs.saveSubscriptions(doc); w.err != nil {
		return time.Time{}, w.err
	}
	return anchor, nil
}

// Stop implements core.Component. The manager owns no background work.
func (*Manager) Stop(ctx context.Context) error { return nil }

func (m *Manager) warn(msg string, err error) {
	if m.log != nil {
		m.log.Warn(msg, "error", err)
	}
}

// acquire takes the inter-process write lock shared with the one-shot
// auto-update process. An empty path disables the lock.
func (m *Manager) acquire() (func(), error) {
	if m.lockPath == "" {
		return func() {}, nil
	}
	return acquireFileLock(m.lockPath)
}

// Add imports a new subscription. A feed with zero usable servers creates no
// subscription and returns a validation error.
func (m *Manager) Add(ctx context.Context, src Source, name string, restricted bool) (Subscription, Report, error) {
	release, err := m.acquire()
	if err != nil {
		return Subscription{}, Report{}, err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.addLocked(ctx, src, name, restricted)
}

func (m *Manager) addLocked(ctx context.Context, src Source, name string, restricted bool) (Subscription, Report, error) {
	if err := validateSource(src); err != nil {
		return Subscription{}, Report{}, err
	}
	if strings.TrimSpace(src.JSON) != "" {
		return Subscription{}, Report{}, errJSONRequiresPreview()
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "name is required")
	}
	if len([]rune(name)) > maxNameRunes {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "name is too long")
	}
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return Subscription{}, Report{}, err
	}
	if len(doc.Subscriptions) >= MaxSubscriptions {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeConflict, "subscriptions.add", "subscription limit reached")
	}

	body, err := m.fetch(ctx, src)
	if err != nil {
		return Subscription{}, Report{}, err
	}
	now := m.now()
	parsed, rejected, meta, parseErr := ParseImport(body, now)
	if parseErr != nil {
		return Subscription{}, Report{}, parseErr
	}
	// Content classification is part of the parser result: a URL or file can
	// deliver an Xray JSON document just as a pasted value can. Manual JSON must
	// use preview and confirmation, while ordinary URI subscription content
	// keeps the existing direct add path.
	if isXrayJSONFormat(meta.Format) {
		return Subscription{}, Report{}, errJSONRequiresPreview()
	}
	report := buildReportWithMeta("", parsed, rejected, meta)
	if len(parsed) == 0 {
		return Subscription{}, report, vmerrors.New(vmerrors.CodeValidation, "subscriptions.add",
			"no usable servers in the subscription")
	}

	return m.persistParsedLocked(src, name, restricted, parsed, rejected, meta)
}

// errJSONRequiresPreview is the stable rejection for every direct add of Xray
// JSON, whether the content comes from a pasted value, a URL or a file.
func errJSONRequiresPreview() error {
	return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add",
		"Xray JSON must be imported through preview and confirmation")
}

// persistParsedLocked stores exactly the already validated server set. It is
// shared by direct add and preview confirmation; it never re-downloads or
// re-parses the source. A confirmed Xray JSON import is static: its URL/file
// source is dropped here, so a later update cannot import changed content
// without a new preview and confirmation.
func (m *Manager) persistParsedLocked(src Source, name string, restricted bool, parsed []Server, rejected []RejectedEntry, meta ImportMeta) (Subscription, Report, error) {
	if isXrayJSONFormat(meta.Format) {
		src = Source{}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "name is required")
	}
	if len([]rune(name)) > maxNameRunes {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "name is too long")
	}
	report := buildReportWithMeta("", parsed, rejected, meta)
	if len(parsed) == 0 {
		return Subscription{}, report, vmerrors.New(vmerrors.CodeValidation, "subscriptions.add",
			"no usable servers in the subscription")
	}
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return Subscription{}, report, err
	}
	if len(doc.Subscriptions) >= MaxSubscriptions {
		return Subscription{}, report, vmerrors.New(vmerrors.CodeConflict, "subscriptions.add", "subscription limit reached")
	}

	now := m.now()
	id := m.newID(name, now)
	servers := AssignIDs(parsed, fmt.Sprintf("%d", now.UnixNano()))
	for i := range servers {
		servers[i].SubscriptionID = id
		servers[i].Restricted = restricted
	}
	report.SubscriptionID = id
	existing, err := m.fs.loadServers()
	if err != nil {
		return Subscription{}, report, err
	}
	next := make([]storedServer, 0, len(existing)+len(servers))
	next = append(next, existing...)
	next = append(next, toStored(servers)...)

	stored := storedSubscription{
		ID:         id,
		Name:       name,
		URL:        strings.TrimSpace(src.URL),
		File:       strings.TrimSpace(src.File),
		Restricted: restricted,
		State:      StateOK,
		Order:      len(doc.Subscriptions) + 1,
		CreatedAt:  unixMilli(now),
		UpdatedAt:  unixMilli(now),
		Report:     toStoredReport(report),
	}
	doc.Subscriptions = append(doc.Subscriptions, stored)
	if pub := m.publish("subscriptions.add", existing, next, doc); pub.err != nil {
		return Subscription{}, report, pub.err
	}
	m.logInfo("subscription imported", "id", id, "accepted", report.Accepted, "rejected", report.Rejected)
	return toView(stored, len(servers)), report, nil
}

// Update re-reads one subscription. Failures before publication preserve the
// previous server set. Once the new set is published, Update attempts to
// reconcile the manual selection with the server set actually present in
// servers.json, even when publication reports a storage error. If writing the
// candidate fails, the storage error is returned; the previous candidate
// manual_server_id may remain on disk.
func (m *Manager) Update(ctx context.Context, id string) (Report, error) {
	release, err := m.acquire()
	if err != nil {
		return Report{}, err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.updateLocked(ctx, id)
}

func (m *Manager) updateLocked(ctx context.Context, id string) (Report, error) {
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return Report{}, err
	}
	idx := indexOf(doc.Subscriptions, id)
	if idx < 0 {
		return Report{}, vmerrors.New(vmerrors.CodeNotFound, "subscriptions.update", "unknown subscription")
	}
	previousDoc := cloneSubscriptions(doc)
	stored := doc.Subscriptions[idx]
	previousServers, err := m.fs.loadServers()
	if err != nil {
		return Report{}, err
	}

	if stored.URL == "" && stored.File == "" {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "subscriptions.update",
			"a manual Xray JSON import has no update source")
	}
	body, fetchErr := m.fetch(ctx, Source{URL: stored.URL, File: stored.File})
	if fetchErr != nil {
		return m.failUpdate(doc, idx, reportOf(stored), fetchErr, "download failed")
	}
	now := m.now()
	parsed, rejected, meta, parseErr := ParseImport(body, now)
	if parseErr != nil {
		return m.failUpdate(doc, idx, reportOf(stored), parseErr, "invalid JSON document")
	}
	report := buildReportWithMeta(id, parsed, rejected, meta)
	if len(parsed) == 0 {
		err := vmerrors.New(vmerrors.CodeValidation, "subscriptions.update", "no usable servers in the subscription")
		return m.failUpdate(doc, idx, report, err, "no usable servers")
	}

	servers := AssignIDs(parsed, fmt.Sprintf("%d", now.UnixNano()))
	for i := range servers {
		servers[i].SubscriptionID = id
		servers[i].Restricted = stored.Restricted
		// The records that survive an exact configuration match keep their
		// observed timestamps; new records start now.
		if old := findFirst(previousServers, func(s Server) bool { return MatchesConfig(s, servers[i]) }); old != nil {
			servers[i].FirstSeen = old.FirstSeen
		}
	}

	kept := make([]storedServer, 0, len(previousServers)+len(servers))
	for _, s := range previousServers {
		if s.SubscriptionID != id {
			kept = append(kept, s)
		}
	}
	next := append(kept, toStored(servers)...)

	doc.Subscriptions[idx].State = StateOK
	doc.Subscriptions[idx].LastError = ""
	doc.Subscriptions[idx].UpdatedAt = unixMilli(now)
	doc.Subscriptions[idx].Report = toStoredReport(report)
	pub := m.publish("subscriptions.update", previousServers, next, doc)
	var assignErr error
	if pub.serverSetNew {
		assignErr = m.reconcileAssignments(ctx, next)
	}
	if !pub.serverSetNew && pub.err != nil {
		// servers.json still holds the previous set: the existing selection
		// still references a server of the published set, so it is not touched.
		return Report{}, pub.err
	}

	// The manual selection follows the server set that is actually published.
	// This runs also when publication reported a storage problem, so the
	// selection never keeps an identifier that the published set does not
	// contain; the storage problem is still returned below.
	override := m.reconcileOverride(previousServers, servers, id)
	if assignErr != nil {
		return Report{}, assignErr
	}
	if override.skipped() || override.err == nil {
		if pub.err != nil {
			return Report{}, pub.err
		}
		m.logInfo("subscription updated", "id", id, "accepted", report.Accepted, "rejected", report.Rejected)
		return report, nil
	}
	if pub.err != nil {
		// Both problems are reported; neither is presented as success.
		return Report{}, reconcileStorageError("subscriptions.update", pub.err, override)
	}
	if override.reachedTarget {
		// The candidate holds the new selection but its durability is unknown.
		// All three files describe the new set, so a revert would leave the
		// selection pointing at a server that no longer exists.
		return Report{}, storageError("subscriptions.update",
			"the replacement and the manual selection are published but their durability is not confirmed",
			override)
	}
	rbServers := m.fs.saveServers(previousServers)
	rbSubs := m.fs.saveSubscriptions(previousDoc)
	if rbServers.durable && rbSubs.durable {
		return Report{}, override.err
	}
	return Report{}, storageError("subscriptions.update",
		"the candidate manual selection was not updated and the replacement could not be restored",
		override, rbServers, rbSubs)
}

// failUpdate records the failure on the subscription and preserves the server
// set entirely.
func (m *Manager) failUpdate(doc storedSubscriptions, idx int, report Report, cause error, reason string) (Report, error) {
	doc.Subscriptions[idx].State = StateFailed
	doc.Subscriptions[idx].LastError = reason
	doc.Subscriptions[idx].Report = toStoredReport(report)
	if w := m.fs.saveSubscriptions(doc); w.err != nil {
		return report, w.err
	}
	m.logInfo("subscription update failed; previous server set preserved", "id", doc.Subscriptions[idx].ID)
	if vmerrors.CodeOf(cause) == "" {
		cause = vmerrors.Wrap(vmerrors.CodeValidation, "subscriptions.update", cause)
	}
	return report, cause
}

// reconcileOverride applies the exact-comparison rule of document 13 section
// 3.1 to the persistent candidate preference. The comparison lives only in
// this update; nothing is stored as history. The confirmed settings document is
// never changed.
func (m *Manager) reconcileOverride(previous []storedServer, next []Server, subscriptionID string) fileWrite {
	result := m.candidates.Update(func(cfg *config.Config) error {
		if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
			return nil
		}
		var pinned *Server
		for i := range previous {
			if previous[i].ID == *cfg.ManualServerID {
				s := fromStored(previous[i])
				pinned = &s
				break
			}
		}
		// Only the updated subscription can affect its own pinned server. An
		// override into another subscription's set is left untouched.
		if pinned != nil && pinned.SubscriptionID != subscriptionID {
			return nil
		}
		if pinned == nil {
			// The referenced server is gone; return to automatic selection.
			cfg.SelectionMode = config.SelectionAuto
			cfg.ManualServerID = nil
			return nil
		}
		for i := range next {
			if next[i].SubscriptionID == subscriptionID && MatchesConfig(*pinned, next[i]) {
				id := next[i].ID
				cfg.ManualServerID = &id
				return nil
			}
		}
		cfg.SelectionMode = config.SelectionAuto
		cfg.ManualServerID = nil
		return nil
	})
	return candidateFileWrite(result)
}

// Remove clears the candidate manual preference when the selected server is
// no longer present in the published server set. The candidate update is
// attempted even when publication reports a storage error. The confirmed
// settings document is never changed.
func (m *Manager) Remove(ctx context.Context, id string) error {
	release, lockErr := m.acquire()
	if lockErr != nil {
		return lockErr
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()

	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return err
	}
	idx := indexOf(doc.Subscriptions, id)
	if idx < 0 {
		return vmerrors.New(vmerrors.CodeNotFound, "subscriptions.remove", "unknown subscription")
	}
	servers, err := m.fs.loadServers()
	if err != nil {
		return err
	}
	docBefore := cloneSubscriptions(doc)
	keptServers := make([]storedServer, 0, len(servers))
	removedIDs := make(map[string]bool)
	for _, s := range servers {
		if s.SubscriptionID == id {
			removedIDs[s.ID] = true
			continue
		}
		keptServers = append(keptServers, s)
	}
	kept := append([]storedSubscription(nil), doc.Subscriptions[:idx]...)
	kept = append(kept, doc.Subscriptions[idx+1:]...)
	for i := range kept {
		kept[i].Order = i + 1
	}
	doc.Subscriptions = kept
	pub := m.publish("subscriptions.remove", servers, keptServers, doc)
	if pub.serverSetNew {
		if assignErr := m.reconcileAssignments(ctx, keptServers); assignErr != nil {
			return assignErr
		}
	}

	if pub.serverSetNew {
		// The selected server is absent from the published set: clear the
		// candidate preference even when the removal reported a storage problem.
		result := m.candidates.Update(func(cfg *config.Config) error {
			if cfg.ManualServerID == nil || !removedIDs[*cfg.ManualServerID] {
				return nil
			}
			cfg.SelectionMode = config.SelectionAuto
			cfg.ManualServerID = nil
			return nil
		})
		override := candidateFileWrite(result)
		if override.err != nil {
			if pub.err != nil {
				return reconcileStorageError("subscriptions.remove", pub.err, override)
			}
			if override.reachedTarget {
				return storageError("subscriptions.remove",
					"the removal and the cleared manual selection are published but their durability is not confirmed",
					override)
			}
			rbServers := m.fs.saveServers(servers)
			rbSubs := m.fs.saveSubscriptions(docBefore)
			if rbServers.durable && rbSubs.durable {
				return override.err
			}
			return storageError("subscriptions.remove",
				"the candidate manual selection was not updated and the removal could not be restored",
				override, rbServers, rbSubs)
		}
	}
	return pub.err
}

// reconcileAssignments hands the published server IDs to the assignment owner.
// A failure is returned to the caller so a partial update is not reported as
// success; the published server set is not rolled back by this step.
func (m *Manager) reconcileAssignments(ctx context.Context, servers []storedServer) error {
	if m.onServers == nil {
		return nil
	}
	ids := make([]string, 0, len(servers))
	for _, s := range servers {
		ids = append(ids, s.ID)
	}
	if err := m.onServers(ctx, ids); err != nil {
		m.logInfo("server-to-profile assignments were not reconciled", "error", err)
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.assignments", err)
	}
	return nil
}

// Reorder saves a new subscription order. The list must be a permutation of
// the current IDs.
func (m *Manager) Reorder(ctx context.Context, ids []string) error {
	release, lockErr := m.acquire()
	if lockErr != nil {
		return lockErr
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()

	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return err
	}
	if len(ids) != len(doc.Subscriptions) {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.reorder", "ids must list every subscription")
	}
	position := make(map[string]int, len(ids))
	for i, id := range ids {
		if _, dup := position[id]; dup {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.reorder", "duplicate id")
		}
		position[id] = i
	}
	for _, s := range doc.Subscriptions {
		if _, ok := position[s.ID]; !ok {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.reorder", "unknown id")
		}
	}
	sort.SliceStable(doc.Subscriptions, func(i, j int) bool {
		return position[doc.Subscriptions[i].ID] < position[doc.Subscriptions[j].ID]
	})
	for i := range doc.Subscriptions {
		doc.Subscriptions[i].Order = i + 1
	}
	return m.fs.saveSubscriptions(doc).err
}

// List returns the saved subscriptions in order.
func (m *Manager) List(ctx context.Context) ([]Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return nil, err
	}
	servers, err := m.fs.loadServers()
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(doc.Subscriptions))
	for _, s := range servers {
		counts[s.SubscriptionID]++
	}
	out := make([]Subscription, 0, len(doc.Subscriptions))
	for _, s := range doc.Subscriptions {
		out = append(out, toView(s, counts[s.ID]))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out, nil
}

// Report returns the last stored import report of one subscription.
func (m *Manager) Report(ctx context.Context, id string) (Report, error) {
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return Report{}, err
	}
	idx := indexOf(doc.Subscriptions, id)
	if idx < 0 {
		return Report{}, vmerrors.New(vmerrors.CodeNotFound, "subscriptions.report", "unknown subscription")
	}
	return reportOf(doc.Subscriptions[idx]), nil
}

// Servers returns the current server set, optionally filtered by subscription.
func (m *Manager) Servers(ctx context.Context, subscriptionID string) ([]Server, error) {
	stored, err := m.fs.loadServers()
	if err != nil {
		return nil, err
	}
	out := make([]Server, 0, len(stored))
	for _, s := range stored {
		if subscriptionID != "" && s.SubscriptionID != subscriptionID {
			continue
		}
		out = append(out, fromStored(s))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SubscriptionID != out[j].SubscriptionID {
			return out[i].SubscriptionID < out[j].SubscriptionID
		}
		return out[i].Order < out[j].Order
	})
	return out, nil
}

// Server returns one server of the current set.
func (m *Manager) Server(ctx context.Context, id string) (Server, error) {
	stored, err := m.fs.loadServers()
	if err != nil {
		return Server{}, err
	}
	for _, s := range stored {
		if s.ID == id {
			return fromStored(s), nil
		}
	}
	return Server{}, vmerrors.New(vmerrors.CodeNotFound, "servers.get", "unknown server")
}

// GetAutoUpdate returns the candidate policy and the derived run times. The
// next run is reported only when the confirmed schedule matches the candidate,
// because a candidate-only change has not been applied to the crontab.
func (m *Manager) GetAutoUpdate(ctx context.Context) (AutoUpdate, error) {
	snap, err := m.candidates.Load()
	if err != nil {
		return AutoUpdate{}, err
	}
	cfg := snap.Candidate
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return AutoUpdate{}, err
	}
	interval := cfg.Subscription.Autoupdate.IntervalHours
	last := timeFromMilli(doc.LastScheduledRun)
	var next time.Time
	if cfg.Subscription.Autoupdate == snap.Confirmed.Subscription.Autoupdate && cfg.Subscription.Autoupdate.Enabled {
		anchor := m.anchorFrom(doc.ScheduleAnchor)
		if anchor.IsZero() {
			next = firstRun(m.now(), interval)
		} else {
			next = scheduleFor(anchor, interval).next(m.now())
		}
	}
	return AutoUpdate{
		Enabled:       cfg.Subscription.Autoupdate.Enabled,
		IntervalHours: interval,
		LastRun:       last,
		NextRun:       next,
	}, nil
}

// SetAutoUpdate edits the candidate policy only. The confirmed settings
// document, crontab entry and stored schedule anchor are not changed; the
// candidate becomes active only through the future approved Commit path.
func (m *Manager) SetAutoUpdate(ctx context.Context, enabled bool, intervalHours int) error {
	release, lockErr := m.acquire()
	if lockErr != nil {
		return lockErr
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()

	if enabled {
		switch intervalHours {
		case 6, 12, 24:
		default:
			return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.set_autoupdate",
				"interval_hours must be 6, 12 or 24")
		}
	}
	result := m.candidates.Update(func(cfg *config.Config) error {
		cfg.Subscription.Autoupdate.Enabled = enabled
		if enabled {
			cfg.Subscription.Autoupdate.IntervalHours = intervalHours
		}
		return nil
	})
	if result.Err != nil {
		write := candidateFileWrite(result)
		if write.reachedTarget {
			return storageError("subscriptions.set_autoupdate",
				"the change is published but its durability is not confirmed", write)
		}
		return result.Err
	}
	return nil
}

// AutoupdateAll is the single scheduled entry point used by crond. It runs the
// same update code once, without retries, and records the run time.
func (m *Manager) AutoupdateAll(ctx context.Context) error {
	release, lockErr := m.acquire()
	if lockErr != nil {
		return lockErr
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, err := m.fs.loadSettings()
	if err != nil || !cfg.Subscription.Autoupdate.Enabled {
		return err
	}
	doc, err := m.fs.loadSubscriptions()
	if err != nil {
		return err
	}
	var firstErr error
	for _, s := range doc.Subscriptions {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if _, err := m.updateLocked(ctx, s.ID); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	doc, loadErr := m.fs.loadSubscriptions()
	if loadErr == nil {
		doc.LastScheduledRun = unixMilli(m.now())
		if w := m.fs.saveSubscriptions(doc); w.err != nil && firstErr == nil {
			firstErr = w.err
		}
	}
	return firstErr
}

// fetch reads a URL or a local file under the import bounds.
func (m *Manager) fetch(ctx context.Context, src Source) ([]byte, error) {
	if strings.TrimSpace(src.JSON) != "" {
		body := []byte(src.JSON)
		if len(body) > maxFeedBytes {
			return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "JSON input is too large")
		}
		return body, nil
	}
	if strings.TrimSpace(src.File) != "" {
		return readImportFile(strings.TrimSpace(src.File))
	}
	raw := strings.TrimSpace(src.URL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "url must be http or https")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "invalid url")
	}
	req.Header.Set("Accept", "text/plain, */*")
	resp, err := m.client.Do(req)
	if err != nil {
		if ctx.Err() != nil || isTimeout(err) {
			return nil, vmerrors.New(vmerrors.CodeTimeout, "subscriptions.fetch", "download timed out")
		}
		switch {
		case errors.Is(err, errInsecureRedirect):
			return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch",
				"an https subscription may not redirect to http")
		case errors.Is(err, errTooManyRedirects):
			return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "too many redirects")
		case errors.Is(err, errUnsupportedRedirect):
			return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "unsupported redirect scheme")
		}
		// The client error contains the complete URL, including any provider
		// token, so it is never returned, wrapped or logged.
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch",
			fmt.Sprintf("http status %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "response not readable")
	}
	if len(body) > maxFeedBytes {
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "response is too large")
	}
	return body, nil
}

// readImportFile accepts only a regular, non-symlink file inside the import
// size bound. The daemon performs no directory listing and no globbing.
func readImportFile(name string) ([]byte, error) {
	if !filepath.IsAbs(name) {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "file must be an absolute path")
	}
	info, err := os.Lstat(name)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "file is not available")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "symlink import is not allowed")
	}
	if !info.Mode().IsRegular() {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "not a regular file")
	}
	if info.Size() > maxFeedBytes {
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "file is too large")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.fetch", "file is not readable")
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxFeedBytes+1))
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeValidation, "subscriptions.fetch", fmt.Errorf("file is not readable"))
	}
	if len(body) > maxFeedBytes {
		return nil, vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "file is too large")
	}
	return body, nil
}

func validateSource(src Source) error {
	hasURL := strings.TrimSpace(src.URL) != ""
	hasFile := strings.TrimSpace(src.File) != ""
	hasJSON := strings.TrimSpace(src.JSON) != ""
	count := 0
	for _, set := range []bool{hasURL, hasFile, hasJSON} {
		if set {
			count++
		}
	}
	switch {
	case count > 1:
		return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "use exactly one of url, file or json")
	case count == 0:
		return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.add", "url, file or json is required")
	}
	return nil
}

func (m *Manager) newID(name string, now time.Time) string {
	seed := fmt.Sprintf("%s\x00%d\x00%d", name, now.UnixNano(), os.Getpid())
	sum := sha256.Sum256([]byte(seed))
	return "sub_" + hex.EncodeToString(sum[:])[:8]
}

func (m *Manager) logInfo(msg string, kv ...any) {
	if m.log != nil {
		m.log.Info(msg, kv...)
	}
}

// publication is the effect of writing the two-file pair.
type publication struct {
	// serverSetNew is true when servers.json holds the attempted set.
	serverSetNew bool
	// err is the storage problem; nil when both writes are durable.
	err error
}

// publish writes servers.json and then subscriptions.json. Storage replaces one
// file atomically; it provides no multi-file transaction, and a directory-sync
// failure happens after the file is already replaced. Every outcome is
// therefore inspected: the pair is reported as a clean failure only when
// servers.json was restored and that restore was confirmed. The returned
// publication says which server set is actually published, so the caller does
// not have to infer it from the error.
func (m *Manager) publish(op string, prevServers, nextServers []storedServer, nextDoc storedSubscriptions) publication {
	servers := m.fs.saveServers(nextServers)
	if !servers.reachedTarget {
		// servers.json still holds the previous set: nothing was published.
		return publication{err: servers.err}
	}
	subs := m.fs.saveSubscriptions(nextDoc)
	if subs.reachedTarget {
		// Both files describe the new set; only durability can be unknown.
		return publication{serverSetNew: true, err: durabilityError(op, servers, subs)}
	}
	restore := m.fs.saveServers(prevServers)
	if restore.durable {
		return publication{err: subs.err}
	}
	if restore.reachedTarget {
		// The previous set is back, but its durability is not confirmed.
		return publication{err: storageError(op,
			"subscriptions.json was not changed and the restore of servers.json is not confirmed",
			subs, restore)}
	}
	return publication{serverSetNew: true, err: storageError(op,
		"subscriptions.json was not changed and servers.json still contains the new server set",
		servers, subs, restore)}
}

// candidateFileWrite maps a candidate result to the subscription persistence
// diagnostics. A no-op update is reported as skipped, not as a write.
func candidateFileWrite(result config.CandidateWrite) fileWrite {
	if result.Err == nil && !result.Changed {
		return fileWrite{}
	}
	return fileWrite{
		name:          config.CandidateFileName,
		reachedTarget: result.Outcome.Published() || result.Changed,
		durable:       result.Err == nil,
		err:           result.Err,
	}
}

// reconcileStorageError reports a publication problem and a failed manual
// selection write in one VM_ERR_STORAGE, keeping both causes visible.
func reconcileStorageError(op string, publicationErr error, write fileWrite) error {
	return vmerrors.New(vmerrors.CodeStorage, op,
		publicationErr.Error()+"; the manual selection could not be reconciled: "+write.state())
}

// durabilityError returns VM_ERR_STORAGE when a published write could not
// confirm its directory sync, so the caller never reports a clean result. It
// returns nil when every file is durable.
func durabilityError(op string, files ...fileWrite) error {
	uncertain := make([]fileWrite, 0, len(files))
	for _, f := range files {
		if f.err != nil {
			uncertain = append(uncertain, f)
		}
	}
	if len(uncertain) == 0 {
		return nil
	}
	return storageError(op, "the change is published but its durability is not confirmed", uncertain...)
}

// storageError names every affected managed file so the persisted state is
// diagnosable. It never contains a subscription URL or a credential.
func storageError(op, summary string, files ...fileWrite) error {
	parts := make([]string, 0, len(files))
	for _, f := range files {
		parts = append(parts, f.name+": "+f.state())
	}
	return vmerrors.New(vmerrors.CodeStorage, op, summary+" ("+strings.Join(parts, "; ")+")")
}

// cloneSubscriptions copies the document and its records so a rollback can
// restore the exact previous content.
func cloneSubscriptions(doc storedSubscriptions) storedSubscriptions {
	out := doc
	out.Subscriptions = append([]storedSubscription(nil), doc.Subscriptions...)
	return out
}

func indexOf(list []storedSubscription, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

func buildReportWithMeta(subID string, accepted []Server, rejected []RejectedEntry, meta ImportMeta) Report {
	reasons := make([]string, 0, len(rejected))
	for _, r := range rejected {
		reasons = append(reasons, r.Reason)
	}
	return Report{
		SubscriptionID:  subID,
		Accepted:        len(accepted),
		Rejected:        len(rejected),
		Format:          meta.Format,
		Candidates:      meta.Candidates,
		Expanded:        meta.Expanded,
		Reasons:         reasons,
		Entries:         rejected,
		Warnings:        meta.Warnings,
		IgnoredSections: meta.IgnoredSections,
	}
}

func toView(s storedSubscription, servers int) Subscription {
	return Subscription{
		ID:         s.ID,
		Name:       s.Name,
		Restricted: s.Restricted,
		State:      s.State,
		Order:      s.Order,
		Servers:    servers,
		UpdatedAt:  timeFromMilli(s.UpdatedAt),
		LastError:  s.LastError,
	}
}

func reportOf(s storedSubscription) Report {
	rep := Report{SubscriptionID: s.ID}
	if s.Report != nil {
		rep.Accepted = s.Report.Accepted
		rep.Rejected = s.Report.Rejected
		rep.Format = s.Report.Format
		rep.Candidates = s.Report.Candidates
		rep.Expanded = s.Report.Expanded
		rep.Reasons = s.Report.Reasons
		rep.Entries = s.Report.Entries
		rep.Warnings = s.Report.Warnings
		rep.IgnoredSections = s.Report.IgnoredSections
	}
	return rep
}

func toStoredReport(r Report) *storedReport {
	return &storedReport{
		Accepted:        r.Accepted,
		Rejected:        r.Rejected,
		Format:          r.Format,
		Candidates:      r.Candidates,
		Expanded:        r.Expanded,
		Reasons:         r.Reasons,
		Entries:         r.Entries,
		Warnings:        r.Warnings,
		IgnoredSections: r.IgnoredSections,
	}
}

func toStored(servers []Server) []storedServer {
	out := make([]storedServer, len(servers))
	for i, s := range servers {
		out[i] = storedServer{
			ID:                   s.ID,
			SubscriptionID:       s.SubscriptionID,
			Protocol:             s.Protocol,
			Host:                 s.Host,
			Port:                 s.Port,
			Transport:            s.Transport,
			Security:             s.Security,
			SNI:                  s.SNI,
			Fingerprint:          s.Fingerprint,
			PublicKey:            s.PublicKey,
			ShortID:              s.ShortID,
			SpiderX:              s.SpiderX,
			Flow:                 s.Flow,
			Path:                 s.Path,
			HostHeader:           s.HostHeader,
			ServiceName:          s.ServiceName,
			GRPCAuthority:        s.GRPCAuthority,
			GRPCMultiMode:        s.GRPCMultiMode,
			XHTTPMode:            s.XHTTPMode,
			XHTTPExtra:           s.XHTTPExtra,
			Alpn:                 s.Alpn,
			KCPMTU:               s.KCPMTU,
			KCPTTI:               s.KCPTTI,
			KCPUplink:            s.KCPUplink,
			KCPDownlink:          s.KCPDownlink,
			KCPCwnd:              s.KCPCwnd,
			KCPWindow:            s.KCPWindow,
			Name:                 s.Name,
			Order:                s.Order,
			Enabled:              s.Enabled,
			Restricted:           s.Restricted,
			FirstSeen:            unixMilli(s.FirstSeen),
			LastSeen:             unixMilli(s.LastSeen),
			UUID:                 s.UUID,
			Password:             s.Password,
			Encryption:           s.Encryption,
			HysteriaAuth:         s.HysteriaAuth,
			ECHConfigList:        s.ECHConfigList,
			PinnedPeerCertSHA256: s.PinnedPeerCertSHA256,
		}
	}
	return out
}

func fromStored(s storedServer) Server {
	return Server{
		ID:                   s.ID,
		SubscriptionID:       s.SubscriptionID,
		Protocol:             s.Protocol,
		Host:                 s.Host,
		Port:                 s.Port,
		Transport:            s.Transport,
		Security:             s.Security,
		SNI:                  s.SNI,
		Fingerprint:          s.Fingerprint,
		PublicKey:            s.PublicKey,
		ShortID:              s.ShortID,
		SpiderX:              s.SpiderX,
		Flow:                 s.Flow,
		Path:                 s.Path,
		HostHeader:           s.HostHeader,
		ServiceName:          s.ServiceName,
		GRPCAuthority:        s.GRPCAuthority,
		GRPCMultiMode:        s.GRPCMultiMode,
		XHTTPMode:            s.XHTTPMode,
		XHTTPExtra:           s.XHTTPExtra,
		Alpn:                 s.Alpn,
		KCPMTU:               s.KCPMTU,
		KCPTTI:               s.KCPTTI,
		KCPUplink:            s.KCPUplink,
		KCPDownlink:          s.KCPDownlink,
		KCPCwnd:              s.KCPCwnd,
		KCPWindow:            s.KCPWindow,
		Name:                 s.Name,
		Order:                s.Order,
		Enabled:              s.Enabled,
		Restricted:           s.Restricted,
		FirstSeen:            timeFromMilli(s.FirstSeen),
		LastSeen:             timeFromMilli(s.LastSeen),
		UUID:                 s.UUID,
		Password:             s.Password,
		Encryption:           s.Encryption,
		HysteriaAuth:         s.HysteriaAuth,
		ECHConfigList:        s.ECHConfigList,
		PinnedPeerCertSHA256: s.PinnedPeerCertSHA256,
	}
}

func findFirst(servers []storedServer, match func(Server) bool) *Server {
	for _, s := range servers {
		value := fromStored(s)
		if match(value) {
			return &value
		}
	}
	return nil
}
