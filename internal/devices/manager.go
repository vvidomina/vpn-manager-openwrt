package devices

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Options configures the Device Manager. Storage is the only persistent writer.
type Options struct {
	Store   *storage.Store
	Logger  logging.Logger
	Sources []Source
	Audit   AuditFunc
}

// dataStore is the storage surface the manager needs. Production uses
// *storage.Store; tests wrap it to inject publication outcomes.
type dataStore interface {
	Read(name string) ([]byte, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
}

// Manager implements the Device Manager. It owns devices.json logically and
// writes it only through Storage on actual persistent changes.
type Manager struct {
	store   dataStore
	log     logging.Logger
	sources []Source
	audit   AuditFunc
	mu      sync.Mutex

	flightMu sync.Mutex
	flight   *listFlight
}

type listFlight struct {
	done chan struct{}
	res  ListResult
	err  error
}

// New creates the manager. No file is written until a mutation or discovery
// registers a new device.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "devices.new", "storage is not provided")
	}
	sources := opts.Sources
	if sources == nil {
		sources = NewDefaultSources(nil)
	}
	return &Manager{
		store:   opts.Store,
		log:     opts.Logger,
		sources: sources,
		audit:   opts.Audit,
	}, nil
}

// Name implements core.Component.
func (*Manager) Name() string { return "devices" }

// Start implements core.Component. It validates the persistent device file once
// so a corrupt or unsupported file is reported before serving requests. A
// missing file is an empty device set and is not created here.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := m.loadLocked()
	return err
}

// Stop implements core.Component. The manager owns no background work.
func (*Manager) Stop(ctx context.Context) error { return nil }

// List runs deterministic discovery and returns online, offline and unknown
// devices. Concurrent callers coalesce onto one in-flight discovery refresh.
// Newly observed MACs are registered with default settings in one batched
// atomic write. Dynamic refreshes write nothing.
func (m *Manager) List(ctx context.Context) (ListResult, error) {
	m.flightMu.Lock()
	if m.flight != nil {
		f := m.flight
		m.flightMu.Unlock()
		select {
		case <-f.done:
			return f.res, f.err
		case <-ctx.Done():
			return ListResult{}, vmerrors.New(vmerrors.CodeTimeout, "devices.list", "device discovery timed out")
		}
	}
	f := &listFlight{done: make(chan struct{})}
	m.flight = f
	m.flightMu.Unlock()
	f.res, f.err = m.listLocked(ctx)
	close(f.done)
	m.flightMu.Lock()
	m.flight = nil
	m.flightMu.Unlock()
	return f.res, f.err
}

func (m *Manager) listLocked(ctx context.Context) (ListResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return ListResult{}, err
	}
	an := m.analyzeLocked(ctx, records)
	res := ListResult{Discovery: an.discovery}
	known := make(map[string]bool, len(records))
	for _, r := range records {
		known[r.MAC] = true
	}
	added := make([]Record, 0)
	newMACs := make([]string, 0)
	for mac := range an.observed {
		if !known[mac] {
			newMACs = append(newMACs, mac)
		}
	}
	sort.Strings(newMACs)
	for _, mac := range newMACs {
		if len(records)+len(added) >= MaxDevices {
			res.Discovery.LimitReached = true
			res.Discovery.LimitError = string(vmerrors.CodeDeviceLimit)
			break
		}
		added = append(added, Record{MAC: mac, Label: "", Mode: ModeFollow})
	}
	if len(added) > 0 {
		records = append(records, added...)
		if err := m.saveLocked(records); err != nil {
			return ListResult{}, err
		}
	}
	res.Items = buildItems(records, an)
	return res, nil
}

// Resolve returns desired device state for Policy Manager. It reads persisted
// records only and never performs network changes or discovery writes.
func (m *Manager) Resolve(ctx context.Context) ([]Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(records))
	for _, r := range records {
		out = append(out, Assignment{MAC: r.MAC, Mode: r.Mode})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MAC < out[j].MAC })
	return out, nil
}

// Rename sets or clears the user label. Identity and mode are preserved. An
// unchanged label is an idempotent no-op without a write or audit entry.
func (m *Manager) Rename(ctx context.Context, rawMAC, rawLabel string, meta Meta) (Item, error) {
	const op = "vpnmanager.devices.rename"
	mac, err := ValidateMAC(op, rawMAC)
	if err != nil {
		return Item{}, err
	}
	label, err := ValidateLabel(rawLabel)
	if err != nil {
		return Item{}, vmerrors.New(vmerrors.CodeValidation, op, err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return Item{}, err
	}
	idx := recordIndex(records, mac)
	if idx < 0 {
		return Item{}, vmerrors.New(vmerrors.CodeNotFound, op, "device not found")
	}
	old := records[idx].Label
	an := m.analyzeLocked(ctx, records)
	if old == label {
		return itemFor(records[idx], an), nil
	}
	records[idx].Label = label
	if err := m.saveAuditedLocked(ctx, records, meta, mac, "label", old, label); err != nil {
		return Item{}, err
	}
	return itemFor(records[idx], an), nil
}

// SetMode changes the permanent mode. Setting the same mode is an idempotent
// no-op without a write or audit entry.
func (m *Manager) SetMode(ctx context.Context, rawMAC, rawMode string, meta Meta) (Item, error) {
	const op = "vpnmanager.devices.set_mode"
	mac, err := ValidateMAC(op, rawMAC)
	if err != nil {
		return Item{}, err
	}
	mode, err := ParseMode(rawMode)
	if err != nil {
		return Item{}, vmerrors.New(vmerrors.CodeInvalidArgument, op, err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return Item{}, err
	}
	idx := recordIndex(records, mac)
	if idx < 0 {
		return Item{}, vmerrors.New(vmerrors.CodeNotFound, op, "device not found")
	}
	old := records[idx].Mode
	an := m.analyzeLocked(ctx, records)
	if old == mode {
		return itemFor(records[idx], an), nil
	}
	records[idx].Mode = mode
	if err := m.saveAuditedLocked(ctx, records, meta, mac, "mode", string(old), string(mode)); err != nil {
		return Item{}, err
	}
	return itemFor(records[idx], an), nil
}

// SetModeIfCurrent changes the permanent mode only when the current persisted
// record still has expectedMode. It is used for compare-before-restore during
// policy reconciliation rollback so an older operation cannot overwrite a
// newer device-mode mutation. matched is false when the record is absent or
// its current mode differs from expectedMode.
func (m *Manager) SetModeIfCurrent(ctx context.Context, rawMAC, expectedMode, newMode string, meta Meta) (item Item, matched bool, err error) {
	const op = "vpnmanager.devices.set_mode_if_current"
	mac, err := ValidateMAC(op, rawMAC)
	if err != nil {
		return Item{}, false, err
	}
	expected, err := ParseMode(expectedMode)
	if err != nil {
		return Item{}, false, vmerrors.New(vmerrors.CodeInvalidArgument, op, err.Error())
	}
	mode, err := ParseMode(newMode)
	if err != nil {
		return Item{}, false, vmerrors.New(vmerrors.CodeInvalidArgument, op, err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return Item{}, false, err
	}
	idx := recordIndex(records, mac)
	if idx < 0 {
		return Item{}, false, nil
	}
	an := m.analyzeLocked(ctx, records)
	old := records[idx].Mode
	if old != expected {
		return itemFor(records[idx], an), false, nil
	}
	if old == mode {
		return itemFor(records[idx], an), true, nil
	}
	records[idx].Mode = mode
	if err := m.saveAuditedLocked(ctx, records, meta, mac, "mode", string(old), string(mode)); err != nil {
		return Item{}, true, err
	}
	return itemFor(records[idx], an), true, nil
}

// Delete removes a complete device record only when presence is confirmed
// offline. Online and unknown devices are refused.
func (m *Manager) Delete(ctx context.Context, rawMAC string, meta Meta) error {
	const op = "vpnmanager.devices.delete"
	mac, err := ValidateMAC(op, rawMAC)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := m.loadLocked()
	if err != nil {
		return err
	}
	idx := recordIndex(records, mac)
	if idx < 0 {
		return vmerrors.New(vmerrors.CodeNotFound, op, "device not found")
	}
	an := m.analyzeLocked(ctx, records)
	presence := PresenceUnknown
	if r, ok := an.resolved[mac]; ok {
		presence = r.presence
	}
	if presence != PresenceOffline {
		return vmerrors.New(vmerrors.CodeConflict, op,
			"only a confirmed-offline device can be deleted")
	}
	records = append(records[:idx], records[idx+1:]...)
	return m.saveAuditedLocked(ctx, records, meta, mac, "record", "present", "deleted")
}

// saveAuditedLocked writes the device change and its audit record. Storage
// replaces one file at a time, so there is no cross-file transaction. The
// outcome of every write is read: a directory-sync failure after rename means
// the content is already visible and is never reported as unchanged. When the
// audit record is not written, the previous device bytes are restored; each
// restore outcome has its own accurate error.
func (m *Manager) saveAuditedLocked(ctx context.Context, records []Record, meta Meta, mac, field, old, new string) error {
	original, err := m.store.Read(DevicesFile)
	if err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "devices.load", "device storage cannot be read")
	}
	devPublished, devErr := m.writeDevicesLocked(records)
	if !devPublished {
		return devErr
	}
	auditErr := m.auditLocked(ctx, meta, mac, field, old, new)
	if auditErr == nil {
		if devErr != nil {
			return vmerrors.Wrap(vmerrors.CodeStorage, "devices.save",
				fmt.Errorf("device change was published and audited, but the durability of %s is not confirmed: %w", DevicesFile, devErr))
		}
		return nil
	}
	if storage.IsPublished(auditErr) {
		// The audit entry is already visible, so the audit and device files
		// describe the same new state. Restoring the device file here would
		// leave an audit entry for a change that is no longer stored.
		m.warn("device audit write is published without confirmed durability; device change kept",
			"mac", mac, "field", field, "error", auditErr)
		if devErr != nil {
			return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
				fmt.Errorf("device change and audit entry were published, but durability is not confirmed: audit: %v; device: %w", auditErr, devErr))
		}
		return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
			fmt.Errorf("device change and audit entry were published, but the durability of the audit entry is not confirmed: %w", auditErr))
	}
	restoreOutcome, restoreErr := m.store.WriteAtomicOutcome(DevicesFile, original, storage.FileMode)
	if restoreErr == nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
			fmt.Errorf("device change audit failed; the previous device settings were restored: %w", auditErr))
	}
	if restoreOutcome.Published() {
		m.warn("device audit failed; previous device settings restored without confirmed durability",
			"mac", mac, "field", field, "error", restoreErr)
		return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
			fmt.Errorf("device change audit failed; the previous device settings were restored but their durability is not confirmed: %w", restoreErr))
	}
	m.warn("device audit failed; device change could not be rolled back and remains stored",
		"mac", mac, "field", field, "error", restoreErr)
	if devErr != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
			fmt.Errorf("device change audit failed; the device change remains published with unconfirmed durability and could not be rolled back: audit: %v; restore: %w", auditErr, restoreErr))
	}
	return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit",
		fmt.Errorf("device change audit failed; the device change remains stored and could not be rolled back: audit: %v; restore: %w", auditErr, restoreErr))
}

func (m *Manager) writeDevicesLocked(records []Record) (published bool, err error) {
	body, err := marshalDocument(records)
	if err != nil {
		return false, vmerrors.New(vmerrors.CodeStorage, "devices.save", "device storage serialization failed")
	}
	outcome, writeErr := m.store.WriteAtomicOutcome(DevicesFile, body, storage.FileMode)
	if writeErr == nil {
		return true, nil
	}
	if outcome.Published() {
		return true, vmerrors.Wrap(vmerrors.CodeStorage, "devices.save",
			fmt.Errorf("%s: published, directory sync failed: %w", DevicesFile, writeErr))
	}
	return false, vmerrors.New(vmerrors.CodeStorage, "devices.save", "device storage cannot be written")
}

func (m *Manager) auditLocked(ctx context.Context, meta Meta, mac, field, old, new string) error {
	if m.audit == nil {
		return nil
	}
	if meta.Actor == "" {
		meta.Actor = "api"
	}
	if meta.Source == "" {
		meta.Source = "api"
	}
	entry := AuditEntry{
		Actor:  meta.Actor,
		Source: meta.Source,
		Object: "device:" + mac,
		Field:  field,
		Old:    old,
		New:    new,
	}
	if err := m.audit(ctx, entry); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "devices.audit.call",
			fmt.Errorf("settings audit could not be recorded: %w", err))
	}
	return nil
}

func (m *Manager) warn(msg string, kv ...any) {
	if m.log != nil {
		m.log.Warn(msg, kv...)
	}
}

func recordIndex(records []Record, mac string) int {
	for i := range records {
		if records[i].MAC == mac {
			return i
		}
	}
	return -1
}

// ---- Persistent schema and migration -------------------------------------

type storedDocument struct {
	SchemaVersion int      `json:"schema_version"`
	Devices       []Record `json:"devices"`
}

func (m *Manager) loadLocked() ([]Record, error) {
	raw, err := m.store.Read(DevicesFile)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return []Record{}, nil
		}
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.load", "device storage cannot be read")
	}
	if err := rejectDuplicateKeys(raw); err != nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.load", "device storage has duplicate or malformed JSON keys")
	}
	var head struct {
		SchemaVersion *int              `json:"schema_version"`
		Devices       []json.RawMessage `json:"devices"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.load", "device storage is malformed")
	}
	if head.SchemaVersion != nil && *head.SchemaVersion != 1 && *head.SchemaVersion != SchemaVersion {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.load", "unsupported device storage schema version")
	}
	if head.SchemaVersion == nil || *head.SchemaVersion == 1 {
		return m.migrateLocked(raw, head.Devices)
	}
	records, err := parseSchemaV2(raw)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.load", "device storage is malformed or ambiguous")
	}
	return records, nil
}

func parseSchemaV2(raw []byte) ([]Record, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc storedDocument
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if err := ensureEOF(dec); err != nil {
		return nil, err
	}
	if doc.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("unexpected schema version")
	}
	if doc.Devices == nil {
		return nil, fmt.Errorf("devices array is missing")
	}
	return validateRecords(doc.Devices)
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("trailing JSON content")
	}
	return nil
}

// rejectDuplicateKeys refuses ambiguous JSON objects with duplicate keys. The
// standard decoder otherwise silently keeps the last value.
func rejectDuplicateKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := scanJSONValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON content")
	}
	return nil
}

func scanJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyTok.(string)
			if !ok {
				return fmt.Errorf("object key is not a string")
			}
			if seen[key] {
				return fmt.Errorf("duplicate JSON key")
			}
			seen[key] = true
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim('}') {
			return fmt.Errorf("malformed JSON object")
		}
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim(']') {
			return fmt.Errorf("malformed JSON array")
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	return nil
}

func validateRecords(in []Record) ([]Record, error) {
	out := make([]Record, 0, len(in))
	seen := map[string]bool{}
	if len(in) > MaxDevices {
		return nil, fmt.Errorf("device limit exceeded")
	}
	for _, r := range in {
		mac, err := CanonicalMAC(r.MAC)
		if err != nil {
			return nil, fmt.Errorf("invalid device MAC")
		}
		if seen[mac] {
			return nil, fmt.Errorf("duplicate device MAC")
		}
		label, err := ValidateLabel(r.Label)
		if err != nil {
			return nil, fmt.Errorf("invalid device label")
		}
		if !validMode(r.Mode) {
			return nil, fmt.Errorf("invalid device mode")
		}
		seen[mac] = true
		out = append(out, Record{MAC: mac, Label: label, Mode: r.Mode})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MAC < out[j].MAC })
	return out, nil
}

// migrateLocked converts the previously documented device schema (v1 / missing
// schema_version, with obsolete group/profile/temporary/observation fields) to
// the final v2 schema. It preserves MAC identity, labels and permanent modes,
// drops superseded fields, refuses ambiguous/conflicting data, backs up the
// original atomically before publishing, and leaves the original untouched on
// any pre-publication failure.
func (m *Manager) migrateLocked(raw []byte, rawDevices []json.RawMessage) ([]Record, error) {
	if rawDevices == nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device storage is malformed")
	}
	records := make([]Record, 0, len(rawDevices))
	seen := map[string]bool{}
	for _, item := range rawDevices {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(item, &fields); err != nil || fields == nil {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record is malformed")
		}
		var rawID string
		if err := json.Unmarshal(fields["id"], &rawID); err != nil {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has no valid id")
		}
		mac, err := CanonicalMAC(rawID)
		if err != nil {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has an invalid MAC")
		}
		if seen[mac] {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "duplicate device MAC in old file")
		}
		label := ""
		if rawLabel, ok := fields["label"]; ok && string(rawLabel) != "null" {
			if err := json.Unmarshal(rawLabel, &label); err != nil {
				return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has an invalid label")
			}
		}
		label, err = ValidateLabel(label)
		if err != nil {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has an invalid label")
		}
		var rawMode string
		if err := json.Unmarshal(fields["mode"], &rawMode); err != nil {
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has no valid mode")
		}
		var mode Mode
		switch strings.TrimSpace(rawMode) {
		case "default":
			mode = ModeFollow
		case string(ModeFollow):
			mode = ModeFollow
		case string(ModeAlwaysDirect):
			mode = ModeAlwaysDirect
		default:
			return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device record has an unknown mode")
		}
		seen[mac] = true
		records = append(records, Record{MAC: mac, Label: label, Mode: mode})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].MAC < records[j].MAC })

	// The current file is additionally checked for trailing JSON before any write.
	var extra any
	if err := json.Unmarshal(raw, &extra); err != nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device storage is malformed")
	}

	backupName := MigrationBackupFile
	backupOutcome, backupErr := m.store.WriteAtomicOutcome(backupName, raw, storage.FileMode)
	if backupErr != nil {
		if backupOutcome.Published() {
			return nil, vmerrors.Wrap(vmerrors.CodeStorage, "devices.migrate",
				fmt.Errorf("device migration backup was published but its durability is not confirmed: %w", backupErr))
		}
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device migration backup failed")
	}
	backup, err := m.store.Read(backupName)
	if err != nil || !bytes.Equal(backup, raw) {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device migration backup could not be verified")
	}
	body, err := marshalDocument(records)
	if err != nil {
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device migration serialization failed")
	}
	publishOutcome, publishErr := m.store.WriteAtomicOutcome(DevicesFile, body, storage.FileMode)
	if publishErr != nil {
		if publishOutcome.Published() {
			return nil, vmerrors.Wrap(vmerrors.CodeStorage, "devices.migrate",
				fmt.Errorf("device migration was published but its durability is not confirmed: %w", publishErr))
		}
		return nil, vmerrors.New(vmerrors.CodeStorage, "devices.migrate", "device migration could not be published")
	}
	if m.log != nil {
		m.log.Info("device file migrated to schema v2", "backup", backupName, "devices", len(records))
	}
	return records, nil
}

func marshalDocument(records []Record) ([]byte, error) {
	if records == nil {
		records = []Record{}
	}
	sorted := make([]Record, len(records))
	copy(sorted, records)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].MAC < sorted[j].MAC })
	doc := storedDocument{SchemaVersion: SchemaVersion, Devices: sorted}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(body, '\n'), nil
}

func (m *Manager) saveLocked(records []Record) error {
	published, err := m.writeDevicesLocked(records)
	if err != nil {
		if published {
			return vmerrors.Wrap(vmerrors.CodeStorage, "devices.save",
				fmt.Errorf("new device records were published but their durability is not confirmed: %w", err))
		}
		return err
	}
	return nil
}

// ---- Discovery analysis ---------------------------------------------------

type resolvedDevice struct {
	ip       string
	ipRank   int
	hostname string
	presence string
}

type analysis struct {
	discovery Discovery
	resolved  map[string]resolvedDevice
	observed  map[string]bool
}

func (m *Manager) analyzeLocked(ctx context.Context, records []Record) analysis {
	results := m.collectSources(ctx)
	an := analysis{
		discovery: Discovery{State: DiscoveryComplete, MaxDevices: MaxDevices, Sources: make([]SourceStatus, 0, len(results))},
		resolved:  make(map[string]resolvedDevice, len(records)),
		observed:  make(map[string]bool),
	}
	anyUnavailable := false
	anyLimited := false
	seenModes := map[string]bool{}
	for _, res := range results {
		status := res.Status
		if status != SourceOK && status != SourceUnavailable && status != SourceNotInstalled {
			status = SourceUnavailable
		}
		if status == SourceOK && seenModes[res.Name] {
			// Duplicate source names are refused rather than silently merged.
			status = SourceUnavailable
		}
		if status == SourceOK {
			seenModes[res.Name] = true
		}
		reason := ""
		if status != SourceOK {
			reason = formatSourceReason(res.Reason)
		}
		an.discovery.Sources = append(an.discovery.Sources, SourceStatus{Name: res.Name, Status: status, Reason: reason})
		if status == SourceUnavailable {
			anyUnavailable = true
		}
		if status == SourceNotInstalled {
			anyLimited = true
		}
		if status != SourceOK {
			continue
		}
		for _, obs := range res.Observations {
			mac, err := CanonicalMAC(obs.MAC)
			if err != nil {
				continue
			}
			if _, ok := validIPv4(obs.IP); !ok {
				obs.IP = ""
			}
			obs.Hostname = normalizeDynamicHostname(obs.Hostname)
			an.observed[mac] = true
			cur := an.resolved[mac]
			if obs.Fresh {
				cur.presence = PresenceOnline
			}
			// IP precedence: fresh neighbor > DHCP lease > other neighbor hint.
			if obs.IP != "" {
				rank := obsRank(obs)
				if rank > 0 && (cur.ip == "" || rank < cur.ipRank ||
					(rank == cur.ipRank && ipLess(obs.IP, cur.ip))) {
					cur.ip = obs.IP
					cur.ipRank = rank
				}
			}
			an.resolved[mac] = cur
		}
	}
	if anyUnavailable {
		an.discovery.State = DiscoveryDegraded
	} else if anyLimited {
		an.discovery.State = DiscoveryLimited
	}
	// Deterministic hostname choice: among DHCP hints, lowest IPv4 wins.
	dhcpHost := map[string]struct {
		ip   string
		host string
	}{}
	for _, res := range results {
		if res.Status != SourceOK {
			continue
		}
		for _, obs := range res.Observations {
			if obs.Kind != KindDHCP || obs.Hostname == "" {
				continue
			}
			mac, err := CanonicalMAC(obs.MAC)
			if err != nil {
				continue
			}
			cur, ok := dhcpHost[mac]
			if !ok || ipLess(obs.IP, cur.ip) {
				dhcpHost[mac] = struct {
					ip   string
					host string
				}{ip: obs.IP, host: obs.Hostname}
			}
		}
	}
	for mac, hv := range dhcpHost {
		r := an.resolved[mac]
		r.hostname = hv.host
		an.resolved[mac] = r
	}
	for mac, r := range an.resolved {
		if r.presence == PresenceOnline {
			continue
		}
		if anyUnavailable {
			r.presence = PresenceUnknown
		} else {
			r.presence = PresenceOffline
		}
		an.resolved[mac] = r
	}
	for _, rec := range records {
		if _, ok := an.resolved[rec.MAC]; !ok {
			p := PresenceOffline
			if anyUnavailable {
				p = PresenceUnknown
			}
			an.resolved[rec.MAC] = resolvedDevice{presence: p}
		}
	}
	return an
}

func obsRank(obs Observation) int {
	switch {
	case obs.Kind == KindNeighbor && obs.Fresh:
		return 1
	case obs.Kind == KindDHCP:
		return 2
	case obs.Kind == KindNeighborHint:
		return 3
	default:
		return 0
	}
}

func ipLess(a, b string) bool {
	ia, oka := validIPv4(a)
	ib, okb := validIPv4(b)
	if !oka || !okb {
		return a < b
	}
	return bytes.Compare(ia, ib) < 0
}

func (m *Manager) collectSources(ctx context.Context) []SourceResult {
	type indexed struct {
		idx int
		res SourceResult
	}
	ch := make(chan indexed, len(m.sources))
	for i, src := range m.sources {
		go func(i int, src Source) {
			res := SourceResult{Name: src.Name(), Status: SourceUnavailable, Reason: "unavailable"}
			defer func() {
				if recover() != nil {
					res = SourceResult{Name: src.Name(), Status: SourceUnavailable, Reason: "internal_error"}
				}
				ch <- indexed{idx: i, res: res}
			}()
			sctx, cancel := context.WithTimeout(ctx, sourceTimeout)
			defer cancel()
			got, err := src.Collect(sctx)
			if err != nil {
				res = SourceResult{Name: src.Name(), Status: SourceUnavailable, Reason: sanitizeError(err, sctx)}
			} else {
				if got.Name == "" {
					got.Name = src.Name()
				}
				res = got
			}
		}(i, src)
	}
	out := make([]SourceResult, len(m.sources))
	for range m.sources {
		item := <-ch
		out[item.idx] = item.res
	}
	return out
}

func sanitizeError(err error, ctx context.Context) string {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "read_failed"
}

func buildItems(records []Record, an analysis) []Item {
	items := make([]Item, 0, len(records))
	for _, rec := range records {
		items = append(items, itemFor(rec, an))
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		sectionA, sectionB := 0, 1
		if a.Section == "offline" {
			sectionA = 1
		}
		if b.Section == "offline" {
			sectionB = 1
		}
		if sectionA != sectionB {
			return sectionA < sectionB
		}
		if sectionA == 1 && a.Presence != b.Presence {
			// Confirmed offline before unknown.
			return a.Presence == PresenceOffline
		}
		la, lb := strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName)
		if la != lb {
			return la < lb
		}
		return a.MAC < b.MAC
	})
	return items
}

func itemFor(rec Record, an analysis) Item {
	r := an.resolved[rec.MAC]
	presence := r.presence
	if presence == "" {
		presence = PresenceUnknown
	}
	display := rec.Label
	if display == "" {
		display = r.hostname
	}
	if display == "" {
		display = rec.MAC
	}
	section := "offline"
	if presence == PresenceOnline {
		section = "online"
	}
	return Item{
		MAC:         rec.MAC,
		Label:       rec.Label,
		DisplayName: display,
		Hostname:    r.hostname,
		IP:          r.ip,
		Mode:        rec.Mode,
		Presence:    presence,
		Section:     section,
		Deletable:   presence == PresenceOffline,
	}
}
