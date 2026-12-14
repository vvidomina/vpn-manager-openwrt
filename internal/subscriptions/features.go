package subscriptions

import "context"

// The API layer names the feature operations explicitly. These adapters keep
// one implementation behind both the component contract and the API surface.

// ListSubscriptions returns the saved subscriptions in order.
func (m *Manager) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	return m.List(ctx)
}

// AddSubscription imports a new subscription and returns its report.
func (m *Manager) AddSubscription(ctx context.Context, src Source, name string, restricted bool) (Subscription, Report, error) {
	return m.Add(ctx, src, name, restricted)
}

// UpdateSubscription re-reads one subscription.
func (m *Manager) UpdateSubscription(ctx context.Context, id string) (Report, error) {
	return m.Update(ctx, id)
}

// RemoveSubscription deletes one subscription and its servers.
func (m *Manager) RemoveSubscription(ctx context.Context, id string) error {
	return m.Remove(ctx, id)
}

// ReorderSubscriptions saves a new subscription order.
func (m *Manager) ReorderSubscriptions(ctx context.Context, ids []string) error {
	return m.Reorder(ctx, ids)
}

// SubscriptionReport returns the last stored import report.
func (m *Manager) SubscriptionReport(ctx context.Context, id string) (Report, error) {
	return m.Report(ctx, id)
}

// PreviewSubscription parses an import source without changing persistent data.
func (m *Manager) PreviewSubscription(ctx context.Context, sid string, src Source, name string, restricted bool) (Preview, error) {
	return m.Preview(ctx, sid, src, name, restricted)
}

// ConfirmSubscription consumes one preview and imports exactly that set.
func (m *Manager) ConfirmSubscription(ctx context.Context, sid, previewID string, allowPartial bool) (Subscription, Report, error) {
	return m.Confirm(ctx, sid, previewID, allowPartial)
}

// CancelSubscriptionPreview discards one preview without changing data.
func (m *Manager) CancelSubscriptionPreview(ctx context.Context, sid, previewID string) error {
	return m.CancelPreview(sid, previewID)
}
