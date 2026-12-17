// Package logs implements the read-only vpnmanager.logs API. Only three fixed
// log sources under the approved log directory are accessible; callers never
// supply a filesystem path. Reads are bounded by line count and byte size.
package logs

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	// SourceVPNManager is the application log written by vpnmand.
	SourceVPNManager = "vpnmanager.log"
	// SourceAccess is the Xray access log.
	SourceAccess = "access.log"
	// SourceError is the Xray error log.
	SourceError = "error.log"

	// DefaultLines is used when the request omits lines.
	DefaultLines = 20
	// MaxLines is the maximum number of returned lines.
	MaxLines = 100
	// MaxTailBytes is the fixed byte bound for one tail response.
	MaxTailBytes = 256 * 1024
	// ThresholdMB is the fixed rotation threshold for each of the three files.
	ThresholdMB = 1

	defaultStatusPath = "/var/lib/logrotate.status"
	maxStatusBytes    = 1024 * 1024
)

// FileInfo is one entry of the logs.list response.
type FileInfo struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	MTime     int64  `json:"mtime,omitempty"`
	Available bool   `json:"available"`
}

// ListResult is the logs.list response.
type ListResult struct {
	Files []FileInfo `json:"files"`
}

// TailResult is the logs.tail response.
type TailResult struct {
	Lines []string `json:"lines"`
}

// Rotation is the logs.get_rotation response.
type Rotation struct {
	ThresholdMB int    `json:"threshold_mb"`
	LastRun     string `json:"last_run,omitempty"`
}

// Options configures the logs service.
type Options struct {
	LogDir       string
	StatusPath   string
	TimezoneFile string
}

// Service implements the fixed, read-only logs API.
type Service struct {
	logDir       string
	statusPath   string
	timezoneFile string
}

// New validates and creates the logs service.
func New(opts Options) (*Service, error) {
	if strings.TrimSpace(opts.LogDir) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs", "log directory is required")
	}
	logDir := filepath.Clean(opts.LogDir)
	if !filepath.IsAbs(logDir) {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs", "log directory must be absolute")
	}
	statusPath := opts.StatusPath
	if statusPath == "" {
		statusPath = defaultStatusPath
	}
	timezoneFile := opts.TimezoneFile
	if timezoneFile == "" {
		timezoneFile = defaultTZPath
	}
	return &Service{logDir: logDir, statusPath: filepath.Clean(statusPath), timezoneFile: filepath.Clean(timezoneFile)}, nil
}

// Sources returns the fixed approved source names in display order.
func Sources() []string {
	return []string{SourceVPNManager, SourceAccess, SourceError}
}

func (s *Service) sourcePath(name string) (string, bool) {
	switch name {
	case SourceVPNManager:
		return filepath.Join(s.logDir, SourceVPNManager), true
	case SourceAccess:
		return filepath.Join(s.logDir, "xray", SourceAccess), true
	case SourceError:
		return filepath.Join(s.logDir, "xray", SourceError), true
	default:
		return "", false
	}
}

// List returns metadata for all three fixed sources. A missing or unavailable
// source is reported with available=false instead of failing the whole list.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	if err := ctx.Err(); err != nil {
		return ListResult{}, vmerrors.Wrap(vmerrors.CodeTimeout, "vpnmanager.logs.list", err)
	}
	out := ListResult{Files: make([]FileInfo, 0, 3)}
	for _, name := range Sources() {
		info := FileInfo{Name: name}
		path, _ := s.sourcePath(name)
		if s.dirsSafe(name) {
			if st, err := inspectRegular(path); err == nil {
				info.Size = st.Size()
				info.MTime = st.ModTime().Unix()
				info.Available = true
			}
		}
		out.Files = append(out.Files, info)
	}
	return out, nil
}

// Tail returns at most lines recent lines from one approved source. The read
// uses a fixed byte cap and never loads a larger part of the file.
func (s *Service) Tail(ctx context.Context, name string, lines int) (TailResult, error) {
	if err := ctx.Err(); err != nil {
		return TailResult{}, vmerrors.Wrap(vmerrors.CodeTimeout, "vpnmanager.logs.tail", err)
	}
	path, ok := s.sourcePath(name)
	if !ok {
		return TailResult{}, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "unsupported log source")
	}
	if lines != 20 && lines != 50 && lines != 100 {
		return TailResult{}, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "lines must be 20, 50 or 100")
	}
	if err := checkSafePath(s.logDir, path, name); err != nil {
		return TailResult{}, err
	}
	f, err := openNoFollow(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return TailResult{}, vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.logs.tail", "log file not found")
		}
		if errors.Is(err, errSymlink) {
			return TailResult{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log path is not a regular file")
		}
		if os.IsPermission(err) {
			return TailResult{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log file is not readable")
		}
		return TailResult{}, vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log file could not be opened")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return TailResult{}, vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log file could not be inspected")
	}
	if !st.Mode().IsRegular() {
		return TailResult{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log path is not a regular file")
	}
	size := st.Size()
	start := int64(0)
	if size > MaxTailBytes {
		start = size - MaxTailBytes
	}
	if start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return TailResult{}, vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log file could not be seeked")
		}
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxTailBytes+1))
	if err != nil {
		if os.IsPermission(err) {
			return TailResult{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log file is not readable")
		}
		return TailResult{}, vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log file could not be read")
	}
	if len(raw) > MaxTailBytes {
		raw = raw[:MaxTailBytes]
	}
	text := string(raw)
	if start > 0 {
		// Drop the first partial line when the read starts in the middle of a line.
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		} else {
			text = ""
		}
	}
	parts := strings.Split(text, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = logging.RedactSecrets(strings.TrimSuffix(parts[i], "\r"))
	}
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	if parts == nil {
		parts = []string{}
	}
	return TailResult{Lines: parts}, nil
}

// Rotation returns the fixed rotation threshold and, when the fixed logrotate
// status file is readable, the newest recorded run for an approved log path.
func (s *Service) Rotation(ctx context.Context) (Rotation, error) {
	if err := ctx.Err(); err != nil {
		return Rotation{}, vmerrors.Wrap(vmerrors.CodeTimeout, "vpnmanager.logs.get_rotation", err)
	}
	out := Rotation{ThresholdMB: ThresholdMB}
	if when, ok := s.lastRotation(); ok {
		out.LastRun = when
	}
	return out, nil
}

func (s *Service) lastRotation() (string, bool) {
	if st, err := inspectRegular(s.statusPath); err != nil || !st.Mode().IsRegular() || st.Size() > maxStatusBytes {
		return "", false
	}
	f, err := openNoFollow(s.statusPath)
	if err != nil {
		return "", false
	}
	defer f.Close()
	allowed := map[string]bool{}
	for _, name := range Sources() {
		if p, ok := s.sourcePath(name); ok {
			allowed[p] = true
		}
	}
	zone := loadRouterZone(s.timezoneFile)
	var newest time.Time
	sc := bufio.NewScanner(io.LimitReader(f, maxStatusBytes+1))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "logrotate") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		path := strings.Trim(fields[0], `"`)
		if !allowed[path] {
			continue
		}
		t, ok := statusTimestamp(fields[1], zone)
		if !ok {
			continue
		}
		if newest.IsZero() || t.After(newest) {
			newest = t
		}
	}
	if newest.IsZero() {
		return "", false
	}
	return newest.Format(time.RFC3339), true
}

func (s *Service) dirsSafe(name string) bool {
	if err := checkDirChain(s.logDir); err != nil {
		return false
	}
	if name == SourceAccess || name == SourceError {
		return checkDirChain(filepath.Join(s.logDir, "xray")) == nil
	}
	return true
}

func inspectRegular(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, errSymlink
	}
	return info, nil
}

var errSymlink = errors.New("path is a symlink or not a regular file")

// checkSafePath verifies the log directory and every intermediate path
// component of an approved source. It rejects symlinks and non-directories.
func checkSafePath(logDir, fullPath, source string) error {
	if err := checkDirChain(logDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.logs.tail", "log file not found")
		}
		if errors.Is(err, errSymlink) {
			return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log directory is not a real directory")
		}
		if os.IsPermission(err) {
			return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log directory is not accessible")
		}
		return vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log directory could not be inspected")
	}
	if source == SourceAccess || source == SourceError {
		if err := checkDirChain(filepath.Join(logDir, "xray")); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.logs.tail", "log file not found")
			}
			if errors.Is(err, errSymlink) {
				return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log directory is not a real directory")
			}
			if os.IsPermission(err) {
				return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log directory is not accessible")
			}
			return vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log directory could not be inspected")
		}
	}
	// The full path must stay under the fixed log directory.
	rel, err := filepath.Rel(logDir, fullPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log path is outside the log directory")
	}
	if _, err := inspectRegular(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.logs.tail", "log file not found")
		}
		if errors.Is(err, errSymlink) {
			return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log path is not a regular file")
		}
		if os.IsPermission(err) {
			return vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.logs.tail", "log file is not accessible")
		}
		return vmerrors.New(vmerrors.CodeInternal, "vpnmanager.logs.tail", "log file could not be inspected")
	}
	return nil
}

func checkDirChain(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errSymlink
	}
	return nil
}
