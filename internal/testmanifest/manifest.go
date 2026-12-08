// Package testmanifest — строгий контракт runtime-манифеста Test Build.
// Манифест не является разрешением удалить путь: вызывающий обязан заново
// проверить тип, SHA и APK ownership.
package testmanifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	Version = 1
	MaxSize = 4 << 20
)

var (
	buildIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z.+~_-]{1,64}$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	modeRe    = regexp.MustCompile(`^[0-7]{4}$`)
)

type File struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	UID    int    `json:"uid"`
	GID    int    `json:"gid"`
	SHA256 string `json:"sha256"`
	Source string `json:"source"`
	State  string `json:"state"`
}

type Manifest struct {
	ManifestVersion int      `json:"manifest_version"`
	BuildID         string   `json:"build_id"`
	BuildSHA256     string   `json:"build_sha256"`
	Version         string   `json:"version"`
	InstalledAt     string   `json:"installed_at"`
	Status          string   `json:"status"`
	CreatedDirs     []string `json:"created_dirs"`
	Files           []File   `json:"files"`
}

var statuses = map[string]bool{
	"installing": true, "installed": true, "partial-install": true,
	"removing": true, "partial-remove": true,
}

var states = map[string]bool{
	"pending": true, "installed": true, "removed": true, "preserved": true,
}

// Load читает и полностью проверяет манифест.
func Load(path string) (Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	if len(data) > MaxSize {
		return Manifest{}, fmt.Errorf("manifest: размер превышает %d байт", MaxSize)
	}
	return Parse(data)
}

// Parse проверяет дубликаты ключей, схему и значения.
func Parse(data []byte) (Manifest, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Manifest{}, fmt.Errorf("manifest: пустой файл")
	}
	if err := checkDuplicateKeys(data); err != nil {
		return Manifest{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	if err := ensureEOF(dec); err != nil {
		return Manifest{}, err
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("manifest: лишние данные после JSON")
		}
		return fmt.Errorf("manifest: %w", err)
	}
	return nil
}

// Validate проверяет схему и инварианты.
func (m Manifest) Validate() error {
	if m.ManifestVersion != Version {
		return fmt.Errorf("manifest: неподдерживаемая manifest_version %d", m.ManifestVersion)
	}
	if !buildIDRe.MatchString(m.BuildID) {
		return fmt.Errorf("manifest: недопустимый build_id")
	}
	if !shaRe.MatchString(m.BuildSHA256) {
		return fmt.Errorf("manifest: недопустимый build_sha256")
	}
	if !versionRe.MatchString(m.Version) {
		return fmt.Errorf("manifest: недопустимая version")
	}
	if m.Status == "" || !statuses[m.Status] {
		return fmt.Errorf("manifest: недопустимый status %q", m.Status)
	}
	dirs := map[string]bool{}
	for _, d := range m.CreatedDirs {
		if err := checkAbsPath(d); err != nil {
			return fmt.Errorf("manifest: created_dirs: %w", err)
		}
		if dirs[d] {
			return fmt.Errorf("manifest: повторяющийся created_dirs %s", d)
		}
		dirs[d] = true
	}
	if len(m.Files) == 0 {
		return fmt.Errorf("manifest: files пуст")
	}
	paths := map[string]bool{}
	for i, f := range m.Files {
		if err := checkAbsPath(f.Path); err != nil {
			return fmt.Errorf("manifest: files[%d].path: %w", i, err)
		}
		if paths[f.Path] {
			return fmt.Errorf("manifest: повторяющийся путь %s", f.Path)
		}
		paths[f.Path] = true
		if !modeRe.MatchString(f.Mode) {
			return fmt.Errorf("manifest: files[%d].mode: ожидаются 4 восьмеричные цифры", i)
		}
		if _, err := strconv.ParseUint(f.Mode, 8, 32); err != nil {
			return fmt.Errorf("manifest: files[%d].mode: %w", i, err)
		}
		if f.UID != 0 || f.GID != 0 {
			return fmt.Errorf("manifest: files[%d]: поддерживается только 0:0", i)
		}
		if !shaRe.MatchString(f.SHA256) {
			return fmt.Errorf("manifest: files[%d].sha256: ожидается 64 hex", i)
		}
		if err := checkRelPath(f.Source); err != nil {
			return fmt.Errorf("manifest: files[%d].source: %w", i, err)
		}
		if !states[f.State] {
			return fmt.Errorf("manifest: files[%d].state: недопустимое значение %q", i, f.State)
		}
	}
	return nil
}

// Save атомарно записывает manifest с правами 0600.
func Save(path string, m Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".manifest-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func checkAbsPath(p string) error {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "//") {
		return fmt.Errorf("недопустимый абсолютный путь %q", p)
	}
	if strings.Contains(p, "..") || strings.ContainsAny(p, "\x00\n\r|") {
		return fmt.Errorf("недопустимый путь %q", p)
	}
	if strings.Contains(p, "/./") {
		return fmt.Errorf("недопустимый путь %q", p)
	}
	return nil
}

func checkRelPath(p string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "//") {
		return fmt.Errorf("недопустимый относительный путь %q", p)
	}
	if strings.Contains(p, "..") || strings.ContainsAny(p, "\x00\n\r|") || strings.Contains(p, "/./") {
		return fmt.Errorf("недопустимый относительный путь %q", p)
	}
	return nil
}

// checkDuplicateKeys обходит JSON-токены и запрещает повторение ключей
// в одном объекте на любом уровне.
func checkDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := walkValue(dec); err != nil {
		return err
	}
	return ensureEOF(dec)
}

func walkValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	switch d := tok.(type) {
	case json.Delim:
		switch d {
		case '{':
			seen := map[string]bool{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return fmt.Errorf("manifest: %w", err)
				}
				key, ok := keyTok.(string)
				if !ok {
					return fmt.Errorf("manifest: ключ объекта не строка")
				}
				if seen[key] {
					return fmt.Errorf("manifest: дублирующийся ключ %q", key)
				}
				seen[key] = true
				if err := walkValue(dec); err != nil {
					return err
				}
			}
			if _, err := dec.Token(); err != nil {
				return fmt.Errorf("manifest: %w", err)
			}
		case '[':
			for dec.More() {
				if err := walkValue(dec); err != nil {
					return err
				}
			}
			if _, err := dec.Token(); err != nil {
				return fmt.Errorf("manifest: %w", err)
			}
		default:
			return fmt.Errorf("manifest: неожиданный разделитель %q", d)
		}
	}
	return nil
}
