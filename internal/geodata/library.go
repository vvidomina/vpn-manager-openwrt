package geodata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

var (
	idRE         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	fileRE       = regexp.MustCompile(`^ovpnmngr_(geoip|geosite)_[A-Za-z0-9_-]{1,64}\.dat$`)
	legacyFileRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}\.dat$`)
)

type RefUse struct {
	ProfileID   string `json:"profile_id"`
	ProfileName string `json:"profile_name"`
	RuleIndex   int    `json:"rule_index"`
	RuleID      string `json:"rule_id"`
	Field       string `json:"field"`
	Category    string `json:"category"`
}

func (l *Library) loadRegistryLocked() ([]Dataset, error) {
	data, err := l.store.Read(RegistryFile)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return []Dataset{}, nil
		}
		return nil, err
	}
	var doc registry
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.parse", err)
	}
	if doc.SchemaVersion != RegistrySchema {
		return nil, vmerrors.New(vmerrors.CodeValidation, "geodata.load", "unsupported geodata registry schema_version")
	}
	seenID, seenFile := map[string]bool{}, map[string]bool{}
	for _, b := range builtinAssets() {
		seenID[b.ID] = true
		seenFile[b.File] = true
		if b.LegacyFile != "" {
			seenFile[b.LegacyFile] = true
		}
	}
	if doc.Datasets == nil {
		doc.Datasets = []Dataset{}
	}
	for i := range doc.Datasets {
		if err := validateDataset(doc.Datasets[i]); err != nil {
			return nil, err
		}
		ds := doc.Datasets[i]
		if seenID[ds.ID] || seenFile[ds.File] {
			return nil, vmerrors.New(vmerrors.CodeStorage, "geodata.load", "duplicate or reserved dataset identity")
		}
		seenID[ds.ID], seenFile[ds.File] = true, true
	}
	return doc.Datasets, nil
}

func (l *Library) saveRegistryLocked(items []Dataset) error {
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	data, err := json.MarshalIndent(registry{SchemaVersion: RegistrySchema, Datasets: items}, "", "  ")
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "geodata.save", err)
	}
	data = append(data, '\n')
	if l.saveRegistryHook != nil {
		return l.saveRegistryHook(items)
	}
	if _, err := l.store.WriteAtomicOutcome(RegistryFile, data, 0o600); err != nil {
		return err
	}
	return nil
}

type legacyMove struct {
	oldPath string
	newPath string
}

// migrateLegacyLocked renames legacy unprefixed GeoData files to the owned
// naming convention. Only the two exact legacy built-in names and registered
// legacy <dataset-id>.dat files are considered. Preflight checks all conflicts
// and object types before any mutation; publication is no-overwrite, and a
// registry write failure restores every moved file. On any ambiguity all
// involved files are preserved and an explicit error is returned.
func (l *Library) migrateLegacyLocked() error {
	items, err := l.loadRegistryLocked()
	if err != nil {
		return err
	}
	checkRegular := func(name string) (os.FileInfo, bool, error) {
		path := filepath.Join(l.assetsDir, name)
		st, statErr := os.Lstat(path)
		if os.IsNotExist(statErr) {
			return nil, false, nil
		}
		if statErr != nil {
			return nil, false, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.migrate", statErr)
		}
		if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return nil, false, vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", "legacy GeoData path is not a regular file: "+name)
		}
		return st, true, nil
	}
	var moves []legacyMove
	for _, b := range builtinAssets() {
		if b.LegacyFile == "" || b.LegacyFile == b.File {
			continue
		}
		_, oldExists, err := checkRegular(b.LegacyFile)
		if err != nil {
			return err
		}
		_, newExists, err := checkRegular(b.File)
		if err != nil {
			return err
		}
		if oldExists {
			if newExists {
				return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", fmt.Sprintf("cannot migrate legacy GeoData asset %q to %q: destination already exists; preserving both files", b.LegacyFile, b.File))
			}
			moves = append(moves, legacyMove{oldPath: filepath.Join(l.assetsDir, b.LegacyFile), newPath: filepath.Join(l.assetsDir, b.File)})
		}
	}
	updated := make([]Dataset, len(items))
	copy(updated, items)
	changedRegistry := false
	for i := range updated {
		ds := &updated[i]
		expected := OwnedFileName(ds.Kind, ds.ID)
		if ds.File == expected {
			continue
		}
		_, oldExists, err := checkRegular(ds.File)
		if err != nil {
			return err
		}
		_, newExists, err := checkRegular(expected)
		if err != nil {
			return err
		}
		if oldExists {
			if newExists {
				return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", fmt.Sprintf("cannot migrate legacy dataset %q file %q to %q: destination already exists; preserving both files", ds.ID, ds.File, expected))
			}
			moves = append(moves, legacyMove{oldPath: filepath.Join(l.assetsDir, ds.File), newPath: filepath.Join(l.assetsDir, expected)})
		} else if newExists {
			return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", fmt.Sprintf("cannot migrate legacy dataset %q: file %q is missing while destination %q already exists; preserving both and refusing ambiguous ownership", ds.ID, ds.File, expected))
		}
		ds.File = expected
		changedRegistry = true
	}
	if len(moves) == 0 && !changedRegistry {
		return nil
	}
	var moved []legacyMove
	rollback := func() error {
		var failures []string
		for i := len(moved) - 1; i >= 0; i-- {
			m := moved[i]
			if _, err := os.Lstat(m.oldPath); err == nil {
				failures = append(failures, "legacy path reappeared: "+filepath.Base(m.oldPath))
				continue
			}
			if err := os.Link(m.newPath, m.oldPath); err != nil {
				failures = append(failures, fmt.Sprintf("cannot restore %s: %v", filepath.Base(m.oldPath), err))
				continue
			}
			oldInfo, oldErr := os.Lstat(m.oldPath)
			newInfo, newErr := os.Lstat(m.newPath)
			if oldErr != nil || newErr != nil || oldInfo.Mode()&os.ModeSymlink != 0 || newInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(oldInfo, newInfo) {
				failures = append(failures, "cannot verify restored file: "+filepath.Base(m.oldPath))
				continue
			}
			if err := os.Remove(m.newPath); err != nil {
				failures = append(failures, fmt.Sprintf("cannot remove migrated copy %s: %v", filepath.Base(m.newPath), err))
			}
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	}
	for _, mv := range moves {
		oldInfo, err := os.Lstat(mv.oldPath)
		if err != nil || oldInfo.Mode()&os.ModeSymlink != 0 || !oldInfo.Mode().IsRegular() {
			rbErr := rollback()
			msg := "legacy GeoData path changed during migration: " + filepath.Base(mv.oldPath)
			if rbErr != nil {
				msg += "; rollback incomplete: " + rbErr.Error()
			}
			return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", msg)
		}
		if err := os.Link(mv.oldPath, mv.newPath); err != nil {
			rbErr := rollback()
			msg := fmt.Sprintf("cannot publish owned GeoData file %s: %v", filepath.Base(mv.newPath), err)
			if rbErr != nil {
				msg += "; rollback incomplete: " + rbErr.Error()
			}
			return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", msg)
		}
		newInfo, err := os.Lstat(mv.newPath)
		if err != nil || newInfo.Mode()&os.ModeSymlink != 0 || !newInfo.Mode().IsRegular() || !os.SameFile(oldInfo, newInfo) {
			if err == nil && os.SameFile(oldInfo, newInfo) {
				_ = os.Remove(mv.newPath)
			}
			rbErr := rollback()
			msg := "newly published GeoData path could not be verified: " + filepath.Base(mv.newPath)
			if rbErr != nil {
				msg += "; rollback incomplete: " + rbErr.Error()
			}
			return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", msg)
		}
		if err := os.Remove(mv.oldPath); err != nil {
			if st, sErr := os.Lstat(mv.newPath); sErr == nil && os.SameFile(oldInfo, st) {
				_ = os.Remove(mv.newPath)
			}
			rbErr := rollback()
			msg := fmt.Sprintf("cannot remove legacy GeoData path %s: %v", filepath.Base(mv.oldPath), err)
			if rbErr != nil {
				msg += "; rollback incomplete: " + rbErr.Error()
			}
			return vmerrors.New(vmerrors.CodeStorage, "geodata.migrate", msg)
		}
		moved = append(moved, mv)
	}
	if changedRegistry {
		if err := l.saveRegistryLocked(updated); err != nil {
			rbErr := rollback()
			if rbErr != nil {
				return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.migrate", fmt.Errorf("registry save failed and file rollback is incomplete: %s", rbErr.Error()))
			}
			return err
		}
	}
	for _, m := range moved {
		delete(l.catCache, m.oldPath)
		delete(l.catCache, m.newPath)
		delete(l.geoCache, m.oldPath)
		delete(l.geoCache, m.newPath)
	}
	return nil
}

func validateDataset(ds Dataset) error {
	if !idRE.MatchString(ds.ID) {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "invalid dataset id")
	}
	if ds.Kind != KindGeoIP && ds.Kind != KindGeoSite {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "dataset kind must be geoip or geosite")
	}
	if strings.TrimSpace(ds.Name) == "" || len([]rune(ds.Name)) > 128 {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "dataset name is required and must be at most 128 characters")
	}
	if filepath.Base(ds.File) != ds.File || strings.Contains(ds.File, "..") {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "invalid dataset file name")
	}
	// New and migrated datasets must use the owned naming convention. The
	// exact legacy <id>.dat name is accepted only so an existing registry can
	// be loaded and migrated safely; it is never used for publishing.
	if !fileRE.MatchString(ds.File) || ds.File != OwnedFileName(ds.Kind, ds.ID) {
		if ds.File != ds.ID+".dat" || !legacyFileRE.MatchString(ds.File) {
			return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "dataset file name does not follow the owned naming convention")
		}
	}
	switch ds.Origin {
	case OriginSystem, OriginUser, OriginHAPP:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "invalid dataset origin")
	}
	if ds.System {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.validate", "system datasets are not stored in the user registry")
	}
	if ds.SourceURL != "" {
		if err := ValidateSourceURL(ds.SourceURL); err != nil {
			return err
		}
	}
	return nil
}

// ValidateSourceURL accepts only HTTPS URLs with a host and no credentials,
// fragment, query-provided secrets, loopback or local-network targets.
func ValidateSourceURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.url", "source URL is required and must be at most 2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.url", "source URL must be a plain https URL without credentials, query or fragment")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".lan") {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.url", "source URL must use a public host")
	}
	if strings.Contains(host, ":") || isNumericHost(host) {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.url", "source URL must use a public DNS host name")
	}
	if !strings.Contains(host, ".") {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.url", "source URL must use a public DNS host name")
	}
	return nil
}

func isNumericHost(host string) bool {
	for _, r := range host {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return host != ""
}

func builtinDatasets() []Dataset {
	out := make([]Dataset, 0, 2)
	for _, b := range builtinAssets() {
		out = append(out, Dataset{
			ID: b.ID, Kind: b.Kind, Name: b.Name, File: b.File,
			Origin: OriginSystem, System: true, SourceName: "XTLS/Xray-rules-dat",
			SourceURL: b.UpdateURL, ProvenanceURL: b.Provenance,
			PinnedRevision: PinnedRelease, PinnedCommit: PinnedCommit,
			License: b.License, InitialSHA256: b.RawSHA256,
		})
	}
	return out
}

func (l *Library) allDatasetsLocked() ([]Dataset, error) {
	user, err := l.loadRegistryLocked()
	if err != nil {
		return nil, err
	}
	out := append(builtinDatasets(), user...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].System != out[j].System {
			return out[i].System
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (l *Library) pathForLocked(ds Dataset) string {
	return filepath.Join(l.assetsDir, ds.File)
}

func (l *Library) viewLocked(ds Dataset) View {
	v := View{
		ID: ds.ID, Kind: ds.Kind, Name: ds.Name, File: ds.File, Origin: ds.Origin,
		System: ds.System, SourceName: ds.SourceName, SourceURL: ds.SourceURL,
		ProvenanceURL: ds.ProvenanceURL, PinnedRevision: ds.PinnedRevision,
		PinnedCommit: ds.PinnedCommit, License: ds.License, InitialSHA256: ds.InitialSHA256,
		ImportedFilename: ds.ImportedFilename, Categories: []string{},
	}
	if dl, ok := l.downloads[ds.ID]; ok {
		switch dl.State {
		case "downloading":
			v.DownloadState = "downloading"
		case "failed":
			v.DownloadState = "failed"
			v.DownloadError = dl.Error
		}
	}
	path := l.pathForLocked(ds)
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			if v.DownloadState == "" {
				if ds.SourceURL != "" {
					v.DownloadState = "url_registered"
				} else {
					v.DownloadState = "unavailable"
				}
			}
			if ds.SourceURL != "" {
				v.Limitation = "Registered URL only: press Download in the Builder or import a matching local .dat. Xray's native updater updates existing files and does not bootstrap a missing .dat."
			} else {
				v.Limitation = "No local .dat file is available."
			}
			return v
		}
		v.CategoryError = "local file cannot be inspected"
		return v
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		v.CategoryError = "local asset is not a regular file"
		return v
	}
	if st.Size() > 128*1024*1024 {
		v.CategoryError = "local asset exceeds the 128 MiB parse limit"
		return v
	}
	data, err := os.ReadFile(path)
	if err != nil {
		v.CategoryError = "local file cannot be read"
		return v
	}
	key := path
	cached, ok := l.catCache[key]
	if ok && cached.size == st.Size() && cached.modTime == st.ModTime().UnixNano() {
		v.Categories, v.CategoryError = cached.cats, cached.err
	} else {
		cats, parseErr := parseCategories(ds.Kind, data)
		cached = categoryCache{size: st.Size(), modTime: st.ModTime().UnixNano(), cats: cats, err: ""}
		if parseErr != nil {
			cached.err = parseErr.Error()
		}
		l.catCache[key] = cached
		v.Categories, v.CategoryError = cached.cats, cached.err
	}
	if v.Categories == nil {
		v.Categories = []string{}
	}
	v.Available = v.CategoryError == ""
	if v.Available {
		v.Size = st.Size()
		v.ModifiedAt = st.ModTime().UTC().Format("2006-01-02T15:04:05Z07:00")
		if v.DownloadState == "" {
			v.DownloadState = "ready"
		}
	} else if v.DownloadState == "" {
		if ds.SourceURL != "" {
			v.DownloadState = "url_registered"
		} else {
			v.DownloadState = "unavailable"
		}
	}
	v.UpdateConfigured = ds.SourceURL != "" && v.Available
	if ds.SourceURL != "" && v.Available {
		v.Limitation = "Scheduled updates run through Xray's native geodata updater on its configured cron (initial " + DefaultCron + "). Explicit Download in the Builder can (re)install this file from the registered URL. There is no immediate-update trigger from the library, checksum check or update-status API. Profile rules that expand exact intersections snapshot category contents at compile time; recompile and re-apply the profile to use updated category contents."
	} else if ds.Origin == OriginHAPP && ds.SourceURL == "" {
		v.Limitation = "HAPP declared no supported HTTPS GeoData source URL; keep a local import for this dataset."
	}
	return v
}

// List returns all datasets with observable file and category facts.
func (l *Library) List(ctx context.Context) ([]View, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureSystemLocked(); err != nil {
		return nil, err
	}
	items, err := l.allDatasetsLocked()
	if err != nil {
		return nil, err
	}
	views := make([]View, 0, len(items))
	for _, ds := range items {
		views = append(views, l.viewLocked(ds))
	}
	return views, nil
}

func (l *Library) Get(ctx context.Context, id string) (View, error) {
	views, err := l.List(ctx)
	if err != nil {
		return View{}, err
	}
	for _, v := range views {
		if v.ID == id {
			return v, nil
		}
	}
	return View{}, vmerrors.New(vmerrors.CodeNotFound, "geodata.get", "dataset not found")
}

// ValidateReference checks dataset kind, local file availability and category.
func (l *Library) ValidateReference(ctx context.Context, kind Kind, ref profiles.GeoRef) error {
	v, err := l.Get(ctx, ref.DatasetID)
	if err != nil {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", "dataset does not exist")
	}
	if v.Kind != kind {
		return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", fmt.Sprintf("dataset %s is not a %s dataset", v.ID, kind))
	}
	if !v.Available {
		msg := "dataset is not available locally"
		if v.CategoryError != "" {
			msg += ": " + v.CategoryError
		}
		return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", msg)
	}
	for _, c := range v.Categories {
		if c == ref.Category {
			return nil
		}
	}
	return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", fmt.Sprintf("category %q is not in dataset %s", ref.Category, v.ID))
}

// ValidateProfileReferences checks every GeoIP/GeoSite reference in a profile.
func (l *Library) ValidateProfileReferences(ctx context.Context, p profiles.Profile) error {
	for _, r := range p.Rules {
		if r.GeoIP != nil {
			if err := l.ValidateReference(ctx, KindGeoIP, *r.GeoIP); err != nil {
				return fmt.Errorf("rule %s geoip: %w", r.ID, err)
			}
		}
		if r.GeoSite != nil {
			if err := l.ValidateReference(ctx, KindGeoSite, *r.GeoSite); err != nil {
				return fmt.Errorf("rule %s geosite: %w", r.ID, err)
			}
		}
	}
	return nil
}

// ValidateProfileReferencesForSave allows references to URL-registered datasets
// that are not locally available yet, so a HAPP-imported profile can be saved
// and completed later. Activation still uses strict ValidateProfileReferences.
func (l *Library) ValidateProfileReferencesForSave(ctx context.Context, p profiles.Profile) error {
	for _, r := range p.Rules {
		check := func(kind Kind, ref profiles.GeoRef) error {
			v, err := l.Get(ctx, ref.DatasetID)
			if err != nil {
				return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", "dataset does not exist")
			}
			if v.Kind != kind {
				return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", fmt.Sprintf("dataset %s is not a %s dataset", v.ID, kind))
			}
			if !v.Available {
				if v.SourceURL != "" {
					return nil
				}
				return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", "dataset is not available locally")
			}
			for _, c := range v.Categories {
				if c == ref.Category {
					return nil
				}
			}
			return vmerrors.New(vmerrors.CodeValidation, "geodata.reference", fmt.Sprintf("category %q is not in dataset %s", ref.Category, v.ID))
		}
		if r.GeoIP != nil {
			if err := check(KindGeoIP, *r.GeoIP); err != nil {
				return fmt.Errorf("rule %s geoip: %w", r.ID, err)
			}
		}
		if r.GeoSite != nil {
			if err := check(KindGeoSite, *r.GeoSite); err != nil {
				return fmt.Errorf("rule %s geosite: %w", r.ID, err)
			}
		}
	}
	return nil
}

// ReferenceMap reports profile rule uses of datasets and categories.
func (l *Library) ReferenceMap(profilesList []profiles.Profile) map[string][]RefUse {
	out := map[string][]RefUse{}
	for _, p := range profilesList {
		for i, r := range p.Rules {
			if r.GeoIP != nil {
				out[r.GeoIP.DatasetID] = append(out[r.GeoIP.DatasetID], RefUse{
					ProfileID: p.ID, ProfileName: p.Name, RuleIndex: i, RuleID: r.ID, Field: "geoip", Category: r.GeoIP.Category,
				})
			}
			if r.GeoSite != nil {
				out[r.GeoSite.DatasetID] = append(out[r.GeoSite.DatasetID], RefUse{
					ProfileID: p.ID, ProfileName: p.Name, RuleIndex: i, RuleID: r.ID, Field: "geosite", Category: r.GeoSite.Category,
				})
			}
		}
	}
	return out
}

// UpdaterAssets returns only URL-backed datasets whose local .dat exists.
func (l *Library) UpdaterAssets(ctx context.Context) ([]UpdaterAsset, error) {
	views, err := l.List(ctx)
	if err != nil {
		return nil, err
	}
	assets := make([]UpdaterAsset, 0)
	seenFile := map[string]bool{}
	for _, v := range views {
		if v.SourceURL == "" || !v.Available {
			continue
		}
		if seenFile[v.File] {
			continue
		}
		seenFile[v.File] = true
		assets = append(assets, UpdaterAsset{URL: v.SourceURL, File: v.File})
	}
	if len(assets) > 100 {
		return nil, vmerrors.New(vmerrors.CodeValidation, "geodata.updater", "Xray native geodata updater supports at most 100 assets")
	}
	return assets, nil
}

func (l *Library) UpdaterInfo(ctx context.Context) (UpdaterInfo, error) {
	assets, err := l.UpdaterAssets(ctx)
	if err != nil {
		return UpdaterInfo{}, err
	}
	return UpdaterInfo{
		Cron: DefaultCron, Outbound: DefaultOutbound, Assets: assets,
		Limitations: []string{
			"Only Xray Core's native geodata { cron, outbound, assets } mechanism is used; VPN Manager does not download, schedule or force updates.",
			"The native updater runs on its configured cron after Xray starts; it does not run immediately on startup or catch up missed ticks.",
			"The initial assets must already exist; URL-only registrations remain unavailable until a matching local .dat is imported.",
			"Xray exposes no update progress, last-update time, checksum verification or update-status API. Profile rules that expand exact intersections snapshot category contents at compile time; recompile and re-apply the profile to use category changes made by the native updater.",
		},
	}, nil
}

// Delete removes a user-managed dataset only. System and referenced datasets
// are refused with an explanatory error.
func (l *Library) Delete(ctx context.Context, id string, profilesList []profiles.Profile) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureSystemLocked(); err != nil {
		return err
	}
	if _, ok := l.uploads[id]; ok {
		return vmerrors.New(vmerrors.CodeConflict, "geodata.delete", "dataset has an import in progress")
	}
	if dl, ok := l.downloads[id]; ok && dl.State == "downloading" {
		return vmerrors.New(vmerrors.CodeConflict, "geodata.delete", "dataset has a download in progress")
	}
	items, err := l.allDatasetsLocked()
	if err != nil {
		return err
	}
	idx := -1
	var ds Dataset
	for i, d := range items {
		if d.ID == id {
			idx, ds = i, d
			break
		}
	}
	if idx < 0 {
		return vmerrors.New(vmerrors.CodeNotFound, "geodata.delete", "dataset not found")
	}
	if ds.System {
		return vmerrors.New(vmerrors.CodeForbidden, "geodata.delete", "system-owned datasets cannot be deleted")
	}
	if uses := l.ReferenceMap(profilesList)[id]; len(uses) > 0 {
		return vmerrors.New(vmerrors.CodeConflict, "geodata.delete", fmt.Sprintf("dataset is referenced by %d profile rule(s); remove those references first", len(uses)))
	}
	user := make([]Dataset, 0, len(items))
	for _, d := range items {
		if !d.System && d.ID != id {
			user = append(user, d)
		}
	}
	path := l.pathForLocked(ds)
	backup := path + ".deleting"
	var targetInfo os.FileInfo
	targetExists := false
	if st, statErr := os.Lstat(path); statErr == nil {
		if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return vmerrors.New(vmerrors.CodeForbidden, "geodata.delete", "dataset file is not a regular file")
		}
		targetInfo, targetExists = st, true
	} else if !os.IsNotExist(statErr) {
		return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", statErr)
	}
	if targetExists {
		// Never remove an existing backup object just because its name matches
		// the expected backup path. An existing object may be a foreign file,
		// symlink or recovery data from an interrupted deletion.
		if _, statErr := os.Lstat(backup); statErr == nil {
			return vmerrors.New(vmerrors.CodeConflict, "geodata.delete", "deletion backup already exists; preserving it and refusing deletion")
		} else if !os.IsNotExist(statErr) {
			return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", statErr)
		}
		// Link creates our backup atomically without overwriting an existing
		// path. The target is then unlinked; the backup proves ownership by
		// referring to the same inode as the verified regular target.
		if err := os.Link(path, backup); err != nil {
			if os.IsExist(err) {
				return vmerrors.New(vmerrors.CodeConflict, "geodata.delete", "deletion backup already exists; preserving it and refusing deletion")
			}
			return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", err)
		}
		backupInfo, err := os.Lstat(backup)
		if err != nil || backupInfo.Mode()&os.ModeSymlink != 0 || !backupInfo.Mode().IsRegular() || !os.SameFile(targetInfo, backupInfo) {
			return vmerrors.New(vmerrors.CodeStorage, "geodata.delete", "deletion backup ownership could not be confirmed; preserving it")
		}
		if err := os.Remove(path); err != nil {
			if st, statErr := os.Lstat(backup); statErr == nil && st.Mode()&os.ModeSymlink == 0 && st.Mode().IsRegular() && os.SameFile(targetInfo, st) {
				_ = os.Remove(backup)
			}
			return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", err)
		}
	}
	if err := l.saveRegistryLocked(user); err != nil {
		if targetExists {
			// Restore with a no-overwrite link so a foreign path is never
			// replaced. If restoration fails the backup is preserved.
			if linkErr := os.Link(backup, path); linkErr != nil {
				return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", fmt.Errorf("registry save failed and dataset restore failed: %w", linkErr))
			}
			if st, statErr := os.Lstat(backup); statErr == nil && st.Mode()&os.ModeSymlink == 0 && st.Mode().IsRegular() && os.SameFile(targetInfo, st) {
				_ = os.Remove(backup)
			}
		}
		return err
	}
	if targetExists {
		st, statErr := os.Lstat(backup)
		if statErr != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() || !os.SameFile(targetInfo, st) {
			return vmerrors.New(vmerrors.CodeStorage, "geodata.delete", "deletion backup changed unexpectedly; preserving it for recovery")
		}
		if err := os.Remove(backup); err != nil {
			return vmerrors.Wrap(vmerrors.CodeStorage, "geodata.delete", fmt.Errorf("dataset was deleted but backup cleanup failed: %w", err))
		}
	}
	delete(l.catCache, path)
	delete(l.geoCache, path)
	delete(l.downloads, id)
	return nil
}
