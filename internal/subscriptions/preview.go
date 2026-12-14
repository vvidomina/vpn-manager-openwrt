package subscriptions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	previewTTL        = 5 * time.Minute
	maxStagedPreviews = 32
)

type stagedPreview struct {
	SID        string
	ExpiresAt  time.Time
	Source     Source
	Name       string
	Restricted bool
	Servers    []Server
	Rejected   []RejectedEntry
	Meta       ImportMeta
}

// Preview parses an import source without changing persistent data. The
// returned reference is bound to the authorized rpcd session and is consumed
// once by Confirm or Cancel.
func (m *Manager) Preview(ctx context.Context, sid string, src Source, name string, restricted bool) (Preview, error) {
	if strings.TrimSpace(sid) == "" {
		return Preview{}, vmerrors.New(vmerrors.CodeForbidden, "subscriptions.preview", "authorized session is required")
	}
	if err := validateSource(src); err != nil {
		return Preview{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Preview{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.preview", "name is required")
	}
	if len([]rune(name)) > maxNameRunes {
		return Preview{}, vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.preview", "name is too long")
	}
	body, err := m.fetch(ctx, src)
	if err != nil {
		return Preview{}, err
	}
	now := m.now()
	servers, rejected, meta, err := ParseImport(body, now)
	if err != nil {
		return Preview{}, err
	}
	expires := now.Add(previewTTL)
	preview := Preview{
		ExpiresAt:       expires,
		Format:          meta.Format,
		Candidates:      meta.Candidates,
		Accepted:        len(servers),
		Rejected:        len(rejected),
		Expanded:        meta.Expanded,
		ProtocolCounts:  map[string]int{},
		Servers:         make([]PreviewServer, 0, len(servers)),
		Rejections:      append([]RejectedEntry(nil), rejected...),
		Warnings:        append([]string(nil), meta.Warnings...),
		IgnoredSections: append([]string(nil), meta.IgnoredSections...),
	}
	for _, srv := range servers {
		preview.ProtocolCounts[srv.Protocol]++
		preview.Servers = append(preview.Servers, PreviewServer{
			Name:      srv.Name,
			Protocol:  srv.Protocol,
			Host:      srv.Host,
			Port:      srv.Port,
			Transport: srv.Transport,
			Security:  srv.Security,
		})
	}

	id, err := newPreviewID()
	if err != nil {
		return Preview{}, vmerrors.New(vmerrors.CodeInternal, "subscriptions.preview", "cannot allocate preview id")
	}
	preview.ID = id

	m.previewMu.Lock()
	defer m.previewMu.Unlock()
	m.cleanupPreviewsLocked(now)
	if len(m.previews) >= maxStagedPreviews {
		return Preview{}, vmerrors.New(vmerrors.CodeBusy, "subscriptions.preview", "too many pending previews")
	}
	m.previews[id] = stagedPreview{
		SID:        sid,
		ExpiresAt:  expires,
		Source:     src,
		Name:       name,
		Restricted: restricted,
		Servers:    servers,
		Rejected:   rejected,
		Meta:       meta,
	}
	return preview, nil
}

// Confirm consumes one preview and persists exactly the previewed server set.
// Partial imports require allowPartial=true.
func (m *Manager) Confirm(ctx context.Context, sid, previewID string, allowPartial bool) (Subscription, Report, error) {
	if strings.TrimSpace(sid) == "" {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeForbidden, "subscriptions.confirm", "authorized session is required")
	}
	m.previewMu.Lock()
	m.cleanupPreviewsLocked(m.now())
	staged, ok := m.previews[previewID]
	if !ok {
		m.previewMu.Unlock()
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeNotFound, "subscriptions.confirm", "preview is expired or unknown")
	}
	if staged.SID != sid {
		m.previewMu.Unlock()
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeForbidden, "subscriptions.confirm", "preview belongs to another session")
	}
	delete(m.previews, previewID)
	m.previewMu.Unlock()

	if len(staged.Servers) == 0 {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeValidation, "subscriptions.confirm", "preview has no usable servers")
	}
	if len(staged.Rejected) > 0 && !allowPartial {
		return Subscription{}, Report{}, vmerrors.New(vmerrors.CodeValidation, "subscriptions.confirm", "partial import requires explicit confirmation")
	}

	release, err := m.acquire()
	if err != nil {
		return Subscription{}, Report{}, err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.persistParsedLocked(staged.Source, staged.Name, staged.Restricted, staged.Servers, staged.Rejected, staged.Meta)
}

// CancelPreview discards a preview without changing persistent data.
func (m *Manager) CancelPreview(sid, previewID string) error {
	if strings.TrimSpace(sid) == "" {
		return vmerrors.New(vmerrors.CodeForbidden, "subscriptions.cancel_preview", "authorized session is required")
	}
	m.previewMu.Lock()
	defer m.previewMu.Unlock()
	staged, ok := m.previews[previewID]
	if !ok {
		return vmerrors.New(vmerrors.CodeNotFound, "subscriptions.cancel_preview", "preview is expired or unknown")
	}
	if staged.SID != sid {
		return vmerrors.New(vmerrors.CodeForbidden, "subscriptions.cancel_preview", "preview belongs to another session")
	}
	delete(m.previews, previewID)
	return nil
}

func (m *Manager) cleanupPreviewsLocked(now time.Time) {
	for id, staged := range m.previews {
		if !now.Before(staged.ExpiresAt) {
			delete(m.previews, id)
		}
	}
}

func newPreviewID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "prv_" + hex.EncodeToString(buf[:]), nil
}

func sortedProtocolCounts(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
