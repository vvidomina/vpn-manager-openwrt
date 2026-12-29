// Package storage implements persistent and runtime storage for VPN Manager:
// secure directory creation, containment inside the store root and crash-safe
// atomic writes.
//
// Write order is: temporary file in the same directory -> write -> set
// permissions -> fsync(file) -> close -> atomic publish -> fsync(directory).
// A failed operation never leaves a partially written working file. A failure
// before the rename keeps the previous content. A failure of the directory sync
// happens after rename: the new content is already published, but its durability
// is not confirmed. That case is reported separately (WriteOutcome and
// PublishError); it is never described as an unchanged file.
//
// WriteAtomic replaces one file at a time. It is not a multi-file transaction:
// a caller that writes several files must handle each outcome.
// System files of OpenWrt are not touched.
package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	// DirMode is the permission mode for application directories.
	DirMode os.FileMode = 0o700
	// FileMode is the permission mode for files that may contain secrets.
	FileMode os.FileMode = 0o600
)

// fileOps is the filesystem seam. Production uses the defaultOps values;
// tests replace individual entries to inject controlled failures without any
// production flag.
type fileOps struct {
	createTemp func(dir, pattern string) (*os.File, error)
	writeFile  func(f *os.File, b []byte) (int, error)
	syncFile   func(f *os.File) error
	closeFile  func(f *os.File) error
	chmod      func(name string, mode os.FileMode) error
	rename     func(oldpath, newpath string) error
	link       func(oldpath, newpath string) error
	remove     func(name string) error
	mkdir      func(name string, perm os.FileMode) error
	mkdirAll   func(name string, perm os.FileMode) error
	lstat      func(name string) (os.FileInfo, error)
	syncDir    func(dir string) error
}

func defaultOps() *fileOps {
	return &fileOps{
		createTemp: os.CreateTemp,
		writeFile:  func(f *os.File, b []byte) (int, error) { return f.Write(b) },
		syncFile:   func(f *os.File) error { return f.Sync() },
		closeFile:  func(f *os.File) error { return f.Close() },
		chmod:      os.Chmod,
		rename:     os.Rename,
		link:       os.Link,
		remove:     os.Remove,
		mkdir:      os.Mkdir,
		mkdirAll:   os.MkdirAll,
		lstat:      os.Lstat,
		syncDir:    syncDirectory,
	}
}

// Store is a directory that contains application data. All operations are
// confined to the store root.
type Store struct {
	root string
	ops  *fileOps
}

// New creates a store for root. The root path is not created here: use
// EnsureRoot for that.
func New(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "storage.new", "empty root directory")
	}
	return &Store{root: root, ops: defaultOps()}, nil
}

// Root returns the store root.
func (s *Store) Root() string { return s.root }

// Path resolves name inside the root. Absolute paths, volume names, empty or
// dot components and any ".." component are rejected.
func (s *Store) Path(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, "storage.path", "empty file name")
	}
	// filepath.IsAbs does not treat "/etc/passwd" as absolute on Windows, so
	// leading separators and volume names are checked explicitly. A drive
	// prefix is rejected on every platform so the same names are refused
	// regardless of the host filesystem.
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" ||
		strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) || isDrivePrefix(name) {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, "storage.path", "invalid file name: "+name)
	}
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		if part == "" || part == "." || part == ".." {
			return "", vmerrors.New(vmerrors.CodeInvalidArgument, "storage.path", "invalid file name: "+name)
		}
	}
	full := filepath.Join(s.root, filepath.FromSlash(name))
	rel, err := filepath.Rel(s.root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, "storage.path", "path escapes the store root: "+name)
	}
	return full, nil
}

// EnsureRoot creates the store root with perm when it is missing. An existing
// path must be a real directory and must not be a symbolic link.
func (s *Store) EnsureRoot(perm os.FileMode) error {
	return s.ensureRoot(perm)
}

func (s *Store) ensureRoot(perm os.FileMode) error {
	if perm&os.ModePerm == 0 {
		perm = DirMode
	}
	info, err := s.ops.lstat(s.root)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.root", "root is a symbolic link: "+s.root)
		}
		if !info.IsDir() {
			return vmerrors.New(vmerrors.CodeStorage, "storage.root", "root is not a directory: "+s.root)
		}
		// The store owns its layout: an existing root is brought to the
		// documented mode instead of keeping a weaker one.
		if info.Mode().Perm() != perm {
			if err := s.ops.chmod(s.root, perm); err != nil {
				return mapError("storage.root.chmod", err)
			}
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return mapError("storage.root", err)
	}
	if err := s.ops.mkdirAll(s.root, perm); err != nil {
		return mapError("storage.root.create", err)
	}
	info, err = s.ops.lstat(s.root)
	if err != nil {
		return mapError("storage.root.stat", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return vmerrors.New(vmerrors.CodeStorage, "storage.root", "root is not a directory: "+s.root)
	}
	if err := s.ops.chmod(s.root, perm); err != nil {
		return mapError("storage.root.chmod", err)
	}
	return nil
}

// EnsureDir creates the directory name inside the root with perm. An existing
// managed directory is brought to perm; symbolic links and non-directories are
// refused.
func (s *Store) EnsureDir(name string, perm os.FileMode) error {
	path, err := s.Path(name)
	if err != nil {
		return err
	}
	if perm&os.ModePerm == 0 {
		perm = DirMode
	}
	if err := s.ensureRoot(DirMode); err != nil {
		return err
	}
	if err := s.ensureParent(filepath.Dir(path)); err != nil {
		return err
	}
	info, err := s.ops.lstat(path)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.mkdir", "symbolic link is not allowed: "+name)
		}
		if !info.IsDir() {
			return vmerrors.New(vmerrors.CodeStorage, "storage.mkdir", "path exists and is not a directory: "+name)
		}
		// Managed directories are kept at their documented mode.
		if info.Mode().Perm() != perm {
			if err := s.ops.chmod(path, perm); err != nil {
				return mapError("storage.mkdir.chmod", err)
			}
		}
		return nil
	case os.IsNotExist(err):
		if err := s.ops.mkdir(path, perm); err != nil {
			if os.IsExist(err) {
				return s.EnsureDir(name, perm)
			}
			return mapError("storage.mkdir", err)
		}
		return nil
	default:
		return mapError("storage.mkdir.stat", err)
	}
}

// ensureParent creates every missing component of dir below the root. Each
// existing component must be a real directory; symbolic links are refused so a
// write cannot leave the store through a link.
func (s *Store) ensureParent(dir string) error {
	rel, err := filepath.Rel(s.root, dir)
	if err != nil {
		return mapError("storage.parent", err)
	}
	if rel == "." {
		return nil
	}
	cur := s.root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." || part == ".." {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.parent", "invalid path component: "+part)
		}
		cur = filepath.Join(cur, part)
		info, statErr := s.ops.lstat(cur)
		if statErr != nil {
			if !os.IsNotExist(statErr) {
				return mapError("storage.parent.stat", statErr)
			}
			if mkErr := s.ops.mkdir(cur, DirMode); mkErr != nil && !os.IsExist(mkErr) {
				return mapError("storage.parent.create", mkErr)
			}
			info, statErr = s.ops.lstat(cur)
			if statErr != nil {
				return mapError("storage.parent.stat", statErr)
			}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.parent",
				"symbolic link in path is not allowed: "+cur)
		}
		if !info.IsDir() {
			return vmerrors.New(vmerrors.CodeStorage, "storage.parent", "path component is not a directory: "+cur)
		}
	}
	return nil
}

// Exists reports whether name exists inside the root. A symbolic link is
// reported as an error, not as an existing regular file.
func (s *Store) Exists(name string) (bool, error) {
	path, err := s.Path(name)
	if err != nil {
		return false, err
	}
	info, err := s.ops.lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, mapError("storage.exists", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, vmerrors.New(vmerrors.CodeInvalidArgument, "storage.exists",
			"symbolic link is not allowed: "+name)
	}
	return true, nil
}

// Read reads a file inside the root. A missing file is VM_ERR_NOT_FOUND.
func (s *Store) Read(name string) ([]byte, error) {
	path, err := s.Path(name)
	if err != nil {
		return nil, err
	}
	info, err := s.ops.lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeNotFound, "storage.read", err)
		}
		return nil, mapError("storage.read", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "storage.read",
			"reading through a symbolic link is not allowed: "+name)
	}
	f, err := openNoFollow(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeNotFound, "storage.read", err)
		}
		return nil, mapError("storage.read", err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, mapError("storage.read.data", err)
	}
	return data, nil
}

// WriteOutcome reports what one atomic write actually did.
type WriteOutcome int

const (
	// WriteNotPublished means the target file was not replaced. Every failure
	// before the rename, including the rename itself, has this outcome.
	WriteNotPublished WriteOutcome = iota
	// WritePublishedUnconfirmed means rename() replaced the target file, but the
	// directory sync that makes the replacement durable failed. The new content
	// is readable; a crash can still lose the replacement.
	WritePublishedUnconfirmed
	// WritePublished means the target file was replaced and the directory sync
	// succeeded.
	WritePublished
)

// Published reports whether the target file was replaced.
func (o WriteOutcome) Published() bool { return o != WriteNotPublished }

// PublishError reports a write whose target file was replaced but whose
// durability was not confirmed. The previous content is gone, so the error must
// not be handled as an unchanged file.
type PublishError struct{ Err error }

func (e *PublishError) Error() string { return e.Err.Error() }

func (e *PublishError) Unwrap() error { return e.Err }

// IsPublished reports whether err came from a write that replaced the target
// file. It is false for every failure before publication.
func IsPublished(err error) bool {
	var published *PublishError
	return errors.As(err, &published)
}

// WriteAtomic replaces name atomically with data and perm. A failure before the
// rename keeps the previous file and leaves no temporary file. A directory-sync
// failure after a successful rename returns an error wrapped in PublishError:
// the new content is already published. Use WriteAtomicOutcome to tell the two
// cases apart in code.
func (s *Store) WriteAtomic(name string, data []byte, perm os.FileMode) error {
	outcome, _, err := s.writeAtomic(name, data, perm, false)
	if err != nil && outcome.Published() {
		return &PublishError{Err: err}
	}
	return err
}

// WriteAtomicOutcome replaces name atomically with data and perm and reports
// whether the target file was replaced. err is set in every not-published and
// unconfirmed case, so a caller can decide how to compensate.
func (s *Store) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (WriteOutcome, error) {
	outcome, _, err := s.writeAtomic(name, data, perm, false)
	return outcome, err
}

// WriteAtomicIfAbsent creates name with data and perm only when it does not
// exist yet. The publish step is an exclusive hard-link, so concurrent creators
// cannot overwrite an existing file. created is false when the file already
// existed. A directory-sync failure after the link is a PublishError.
func (s *Store) WriteAtomicIfAbsent(name string, data []byte, perm os.FileMode) (created bool, err error) {
	outcome, created, err := s.writeAtomic(name, data, perm, true)
	if err != nil && outcome.Published() {
		return created, &PublishError{Err: err}
	}
	return created, err
}

// writeAtomic returns the outcome, whether an exclusive write created the file,
// and the error. The outcome and the error always agree: an error after the
// rename is reported with WritePublishedUnconfirmed.
func (s *Store) writeAtomic(name string, data []byte, perm os.FileMode, exclusive bool) (WriteOutcome, bool, error) {
	path, err := s.Path(name)
	if err != nil {
		return WriteNotPublished, false, err
	}
	if perm&os.ModePerm == 0 {
		perm = FileMode
	}
	if err := s.ensureRoot(DirMode); err != nil {
		return WriteNotPublished, false, err
	}
	dir := filepath.Dir(path)
	if err := s.ensureParent(dir); err != nil {
		return WriteNotPublished, false, err
	}

	if info, statErr := s.ops.lstat(path); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return WriteNotPublished, false, vmerrors.New(vmerrors.CodeInvalidArgument, "storage.write",
				"symbolic link is not allowed: "+name)
		}
		if info.IsDir() {
			return WriteNotPublished, false, vmerrors.New(vmerrors.CodeStorage, "storage.write",
				"target is a directory: "+name)
		}
		if exclusive {
			return WriteNotPublished, false, nil
		}
	} else if !os.IsNotExist(statErr) {
		return WriteNotPublished, false, mapError("storage.write.stat", statErr)
	}

	tmp, err := s.ops.createTemp(dir, ".tmp-*")
	if err != nil {
		return WriteNotPublished, false, mapError("storage.write.temp", err)
	}
	tmpName := tmp.Name()
	discard := func() {
		_ = s.ops.closeFile(tmp)
		_ = s.ops.remove(tmpName)
	}

	if _, err := s.ops.writeFile(tmp, data); err != nil {
		discard()
		return WriteNotPublished, false, mapError("storage.write.data", err)
	}
	if err := s.ops.chmod(tmpName, perm); err != nil {
		discard()
		return WriteNotPublished, false, mapError("storage.write.chmod", err)
	}
	if err := s.ops.syncFile(tmp); err != nil {
		discard()
		return WriteNotPublished, false, mapError("storage.write.sync", err)
	}
	if err := s.ops.closeFile(tmp); err != nil {
		_ = s.ops.remove(tmpName)
		return WriteNotPublished, false, mapError("storage.write.close", err)
	}

	if exclusive {
		if linkErr := s.ops.link(tmpName, path); linkErr != nil {
			_ = s.ops.remove(tmpName)
			if os.IsExist(linkErr) {
				return WriteNotPublished, false, nil
			}
			return WriteNotPublished, false, mapError("storage.write.link", linkErr)
		}
		_ = s.ops.remove(tmpName)
	} else {
		if err := s.ops.rename(tmpName, path); err != nil {
			_ = s.ops.remove(tmpName)
			return WriteNotPublished, false, mapError("storage.write.rename", err)
		}
	}

	if err := s.ops.syncDir(dir); err != nil {
		// The rename already replaced the target file. Only its durability is
		// in doubt, so this is published-but-unconfirmed, not an unchanged file.
		return WritePublishedUnconfirmed, exclusive, mapError("storage.write.sync_dir", err)
	}
	return WritePublished, exclusive, nil
}

// Remove deletes one regular file inside the root and synchronizes its
// directory so the removal is durable. A missing file is treated as already
// removed. Symbolic links and directories are refused; the store never removes
// anything outside its root.
func (s *Store) Remove(name string) error {
	path, err := s.Path(name)
	if err != nil {
		return err
	}
	info, err := s.ops.lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return mapError("storage.remove.stat", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.remove", "symbolic link is not allowed: "+name)
	}
	if info.IsDir() {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "storage.remove", "target is a directory: "+name)
	}
	if err := s.ops.remove(path); err != nil && !os.IsNotExist(err) {
		return mapError("storage.remove", err)
	}
	if err := s.ops.syncDir(filepath.Dir(path)); err != nil {
		// The file is already unlinked, but durability of the removal is not
		// confirmed. Report it instead of claiming a durable removal.
		return mapError("storage.remove.sync_dir", err)
	}
	return nil
}

// String implements fmt.Stringer for diagnostics.
func (s *Store) String() string { return fmt.Sprintf("storage{root=%s}", s.root) }

// isDrivePrefix reports a Windows drive prefix such as "C:" or "c:/" in a
// name. It is checked on every platform so path validation is consistent.
func isDrivePrefix(name string) bool {
	if len(name) < 2 || name[1] != ':' {
		return false
	}
	c := name[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// mapError converts a filesystem error into the project error codes.
func mapError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return vmerrors.Wrap(vmerrors.CodeNotFound, op, err)
	}
	if isNoSpace(err) {
		return vmerrors.Wrap(vmerrors.CodeNoSpace, op, err)
	}
	if isReadOnly(err) || errors.Is(err, os.ErrPermission) {
		return vmerrors.Wrap(vmerrors.CodeForbidden, op, err)
	}
	return vmerrors.Wrap(vmerrors.CodeStorage, op, err)
}
