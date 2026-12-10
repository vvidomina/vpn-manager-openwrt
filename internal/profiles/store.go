package profiles

import (
	"encoding/json"
	"os"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// store persists profiles.json and assignments.json through internal/storage,
// the only physical writer. A write reports what the storage actually did, so a
// directory-sync failure after rename is never treated as an unchanged file.

type storedProfiles struct {
	SchemaVersion int       `json:"schema_version"`
	Profiles      []Profile `json:"profiles"`
}

type storedAssignments struct {
	SchemaVersion int          `json:"schema_version"`
	Assignments   []Assignment `json:"assignments"`
}

// dataStore is the storage surface the manager needs. Production uses
// *storage.Store; tests wrap it to inject a failed write.
type dataStore interface {
	Read(name string) ([]byte, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
}

// fileWrite is the known effect of one write to one managed file.
type fileWrite struct {
	name          string
	reachedTarget bool
	durable       bool
	err           error
}

func (w fileWrite) skipped() bool { return w.name == "" }

// state describes the file for a diagnostic. It never contains a secret.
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

type fileStore struct {
	store dataStore
}

func (f *fileStore) loadProfiles() ([]Profile, error) {
	var doc storedProfiles
	ok, err := f.load(ProfilesFile, &doc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []Profile{}, nil
	}
	if doc.SchemaVersion != SchemaVersion {
		return nil, vmerrors.New(vmerrors.CodeValidation, "profiles.load",
			"unsupported profiles schema_version")
	}
	if doc.Profiles == nil {
		doc.Profiles = []Profile{}
	}
	return doc.Profiles, nil
}

func (f *fileStore) saveProfiles(items []Profile) fileWrite {
	if items == nil {
		items = []Profile{}
	}
	return f.save(ProfilesFile, storedProfiles{SchemaVersion: SchemaVersion, Profiles: items})
}

func (f *fileStore) loadAssignments() ([]Assignment, error) {
	var doc storedAssignments
	ok, err := f.load(AssignmentsFile, &doc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []Assignment{}, nil
	}
	if doc.SchemaVersion != SchemaVersion {
		return nil, vmerrors.New(vmerrors.CodeValidation, "profiles.assignments.load",
			"unsupported assignments schema_version")
	}
	if doc.Assignments == nil {
		doc.Assignments = []Assignment{}
	}
	return doc.Assignments, nil
}

func (f *fileStore) saveAssignments(items []Assignment) fileWrite {
	if items == nil {
		items = []Assignment{}
	}
	SortAssignments(items)
	return f.save(AssignmentsFile, storedAssignments{SchemaVersion: SchemaVersion, Assignments: items})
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
		return false, vmerrors.Wrap(vmerrors.CodeStorage, "profiles.parse", err)
	}
	return true, nil
}

func (f *fileStore) save(name string, doc any) fileWrite {
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fileWrite{name: name, err: vmerrors.Wrap(vmerrors.CodeInternal, "profiles.marshal", err)}
	}
	return f.write(name, append(body, '\n'))
}

// write publishes one file and records the storage outcome.
func (f *fileStore) write(name string, body []byte) fileWrite {
	outcome, err := f.store.WriteAtomicOutcome(name, body, storage.FileMode)
	return fileWrite{
		name:          name,
		reachedTarget: outcome.Published(),
		durable:       err == nil,
		err:           err,
	}
}
