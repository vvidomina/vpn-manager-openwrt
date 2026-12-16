// Package logging is the daemon's single logging mechanism. Messages go to
// the provided io.Writer (stderr, which OpenWrt forwards to logread) and,
// when attached, to the approved application log file. No remote logging
// system is used. Secrets (tokens, keys, passwords, UUIDs) are masked before
// they are written.
package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Level is the severity of a message.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// ParseLevel parses a level name; an unknown value is an error.
func ParseLevel(s string) (Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug, nil
	case "info":
		return LevelInfo, nil
	case "warn", "warning":
		return LevelWarn, nil
	case "error":
		return LevelError, nil
	default:
		return 0, fmt.Errorf("unknown log level: %q", s)
	}
}

// Logger is the single logging interface.
type Logger interface {
	Debug(msg string, kv ...any)
	Info(msg string, kv ...any)
	Warn(msg string, kv ...any)
	Error(msg string, kv ...any)
	With(kv ...any) Logger
}

// sink is shared by every derived logger so that With() copies do not lose
// serialization or file attachment. It writes one complete line to each
// configured writer under one mutex.
type sink struct {
	mu         sync.Mutex
	writers    []io.Writer
	report     io.Writer
	fileFailed bool
}

type textLogger struct {
	sink   *sink
	min    Level
	now    func() time.Time
	prefix []any
}

// New creates a logger that writes messages at or above min to w.
func New(w io.Writer, min Level) Logger {
	return &textLogger{sink: &sink{writers: []io.Writer{w}}, min: min, now: time.Now}
}

// NewWithClock is the same logger with an injectable clock (for tests).
func NewWithClock(w io.Writer, min Level, now func() time.Time) Logger {
	return &textLogger{sink: &sink{writers: []io.Writer{w}}, min: min, now: now}
}

// NewSplit creates a logger that writes the same line to system logging
// (stderr) and to a file writer. A file write failure is reported once to
// stderr and does not suppress system logging; writes are retried so logging
// resumes if the file becomes writable again.
func NewSplit(stderr, file io.Writer, min Level) Logger {
	writers := []io.Writer{stderr, file}
	s := &sink{writers: writers, report: stderr}
	return &textLogger{sink: s, min: min, now: time.Now}
}

func (l *textLogger) With(kv ...any) Logger {
	merged := make([]any, 0, len(l.prefix)+len(kv))
	merged = append(merged, l.prefix...)
	merged = append(merged, kv...)
	return &textLogger{sink: l.sink, min: l.min, now: l.now, prefix: Sanitize(merged...)}
}

func (l *textLogger) Debug(msg string, kv ...any) { l.log(LevelDebug, msg, kv...) }
func (l *textLogger) Info(msg string, kv ...any)  { l.log(LevelInfo, msg, kv...) }
func (l *textLogger) Warn(msg string, kv ...any)  { l.log(LevelWarn, msg, kv...) }
func (l *textLogger) Error(msg string, kv ...any) { l.log(LevelError, msg, kv...) }

func (l *textLogger) log(level Level, msg string, kv ...any) {
	if level < l.min {
		return
	}
	all := make([]any, 0, len(l.prefix)+len(kv))
	all = append(all, l.prefix...)
	all = append(all, kv...)
	all = Sanitize(all...)

	var b strings.Builder
	fmt.Fprintf(&b, "%s %-5s %s", l.now().UTC().Format(time.RFC3339), level, msg)
	for i := 0; i+1 < len(all); i += 2 {
		fmt.Fprintf(&b, " %v=%v", all[i], all[i+1])
	}
	b.WriteByte('\n')
	l.write(RedactSecrets(b.String()))
}

func (l *textLogger) write(line string) {
	l.sink.mu.Lock()
	defer l.sink.mu.Unlock()
	for i, w := range l.sink.writers {
		if w == nil {
			continue
		}
		_, err := io.WriteString(w, line)
		if err == nil {
			if i > 0 && l.sink.fileFailed {
				l.sink.fileFailed = false
				if l.sink.report != nil {
					fmt.Fprintf(l.sink.report, "%s WARN  application log file is writable again\n",
						time.Now().UTC().Format(time.RFC3339))
				}
			}
			continue
		}
		if i > 0 && !l.sink.fileFailed && l.sink.report != nil {
			l.sink.fileFailed = true
			fmt.Fprintf(l.sink.report, "%s WARN  application log file write failed; continuing with system logging: %v\n",
				time.Now().UTC().Format(time.RFC3339), err)
		}
	}
}

// fileAttacher is implemented by loggers that share a sink.
type fileAttacher interface {
	attachFile(path string) (io.Closer, error)
}

// AttachFile opens path safely and adds it to the logger's shared sink. The
// returned closer must be called on shutdown. The OpenWrt system logging path
// remains active.
func AttachFile(l Logger, path string) (io.Closer, error) {
	a, ok := l.(fileAttacher)
	if !ok {
		return nil, fmt.Errorf("logger does not support a file sink")
	}
	return a.attachFile(path)
}

func (l *textLogger) attachFile(path string) (io.Closer, error) {
	f, err := OpenFile(path)
	if err != nil {
		return nil, err
	}
	l.sink.mu.Lock()
	l.sink.writers = append(l.sink.writers, f)
	if l.sink.report == nil && len(l.sink.writers) > 0 {
		l.sink.report = l.sink.writers[0]
	}
	l.sink.fileFailed = false
	l.sink.mu.Unlock()
	return f, nil
}

// OpenFile opens the application log for append, creating the approved log
// directory and the file safely. The directory must not be a symlink, the file
// must be a regular non-symlink file, and the file mode is 0600.
func OpenFile(path string) (*os.File, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("empty log file path")
	}
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if err := ensureLogDir(dir); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("log path is not a regular file: %s", path)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	f, err := openLogFile(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("log path is not a regular file: %s", path)
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func ensureLogDir(dir string) error {
	info, err := os.Lstat(dir)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("log directory is not a real directory: %s", dir)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	info, err = os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("log directory is not a real directory: %s", dir)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		return err
	}
	return nil
}

// sensitiveKeys are keys whose values must not enter the log.
var sensitiveKeys = map[string]bool{
	"token":      true,
	"password":   true,
	"secret":     true,
	"key":        true,
	"uuid":       true,
	"privatekey": true,
	"url":        true,
}

// masked is the replacement for a secret value.
const masked = "***"

// Sanitize masks values of sensitive keys. It returns a new slice and does not
// change the original. An odd trailing element is kept as is.
func Sanitize(kv ...any) []any {
	out := make([]any, len(kv))
	copy(out, kv)
	for i := 0; i+1 < len(out); i += 2 {
		k, ok := out[i].(string)
		if !ok {
			continue
		}
		if sensitiveKeys[strings.ToLower(strings.ReplaceAll(k, "_", ""))] {
			out[i+1] = masked
		}
	}
	return out
}

// SortedKeys is a deterministic-output helper for tests and reports.
func SortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
