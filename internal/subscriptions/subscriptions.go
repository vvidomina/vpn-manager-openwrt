package subscriptions

import (
	"context"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Subscriptions is the Subscription Manager contract (document 11 section 8)
// extended with the read and auto-update operations of the approved API
// registry (document 12 section 3.4).
type Subscriptions interface {
	Add(ctx context.Context, src Source, name string, restricted bool) (Subscription, Report, error)
	Update(ctx context.Context, id string) (Report, error)
	Remove(ctx context.Context, id string) error
	Reorder(ctx context.Context, ids []string) error
	List(ctx context.Context) ([]Subscription, error)
	Report(ctx context.Context, id string) (Report, error)
	Servers(ctx context.Context, subscriptionID string) ([]Server, error)
	Server(ctx context.Context, id string) (Server, error)
	GetAutoUpdate(ctx context.Context) (AutoUpdate, error)
	SetAutoUpdate(ctx context.Context, enabled bool, intervalHours int) error
}

// Stub is the diagnostic fallback used when persistent storage is not
// available. Every operation reports VM_ERR_UNSUPPORTED and changes nothing.
type Stub struct{}

// NewStub creates the fallback implementation.
func NewStub() *Stub { return &Stub{} }

// Name implements core.Component.
func (*Stub) Name() string { return "subscriptions" }

// Start implements core.Component; it performs no work.
func (*Stub) Start(ctx context.Context) error { return nil }

// Stop implements core.Component.
func (*Stub) Stop(ctx context.Context) error { return nil }

// Add implements Subscriptions; no subscription is created.
func (*Stub) Add(ctx context.Context, src Source, name string, restricted bool) (Subscription, Report, error) {
	return Subscription{}, Report{}, vmerrors.Unsupported("subscriptions.add", "subscription import")
}

// Update implements Subscriptions; nothing is downloaded.
func (*Stub) Update(ctx context.Context, id string) (Report, error) {
	return Report{}, vmerrors.Unsupported("subscriptions.update", "subscription update")
}

// Remove implements Subscriptions; nothing is deleted.
func (*Stub) Remove(ctx context.Context, id string) error {
	return vmerrors.Unsupported("subscriptions.remove", "subscription removal")
}

// Reorder implements Subscriptions; no order is saved.
func (*Stub) Reorder(ctx context.Context, ids []string) error {
	return vmerrors.Unsupported("subscriptions.reorder", "subscription order")
}

// List implements Subscriptions; no list is produced.
func (*Stub) List(ctx context.Context) ([]Subscription, error) {
	return nil, vmerrors.Unsupported("subscriptions.list", "subscription list")
}

// Report implements Subscriptions; no report exists.
func (*Stub) Report(ctx context.Context, id string) (Report, error) {
	return Report{}, vmerrors.Unsupported("subscriptions.report", "import report")
}

// Servers implements Subscriptions; no server set exists.
func (*Stub) Servers(ctx context.Context, subscriptionID string) ([]Server, error) {
	return nil, vmerrors.Unsupported("servers.list", "server registry")
}

// Server implements Subscriptions; no server exists.
func (*Stub) Server(ctx context.Context, id string) (Server, error) {
	return Server{}, vmerrors.Unsupported("servers.get", "server registry")
}

// GetAutoUpdate implements Subscriptions; no policy is stored.
func (*Stub) GetAutoUpdate(ctx context.Context) (AutoUpdate, error) {
	return AutoUpdate{}, vmerrors.Unsupported("subscriptions.get_autoupdate", "subscription auto-update")
}

// SetAutoUpdate implements Subscriptions; no policy is stored.
func (*Stub) SetAutoUpdate(ctx context.Context, enabled bool, intervalHours int) error {
	return vmerrors.Unsupported("subscriptions.set_autoupdate", "subscription auto-update")
}
