package xray

import (
	"context"
	"os"
	"time"
)

// TProxyReadiness returns the structured readiness snapshot for the transparent
// listener on port. It never blocks on process state changes: the current
// process identity, active configuration and socket evidence are captured in
// one snapshot. Errors are reserved for context cancellation and internal
// failures; unavailable, permission-denied, unsupported or stale evidence is
// reported in the snapshot as unknown or not_ready.
func (m *ProcessManager) TProxyReadiness(ctx context.Context, port int) (ReadinessSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return ReadinessSnapshot{}, err
	}
	m.mu.Lock()
	running := m.cmd != nil && m.pid > 0
	pid := m.pid
	childStart := m.childStart
	configHashValue := m.configHash
	configGeneration := m.configGen
	cfgPath := m.cfgPath
	procRoot := m.procRoot
	binary := m.binary
	inspect := m.inspectSockets
	m.mu.Unlock()

	if inspect == nil {
		inspect = inspectTProxySockets
	}
	snap := evaluateReadiness(readinessInput{
		running:          running,
		pid:              pid,
		childStart:       childStart,
		procRoot:         procRoot,
		binary:           resolveBinary(binary),
		configHash:       configHashValue,
		configGeneration: configGeneration,
		cfgPath:          cfgPath,
		port:             port,
		readStat:         readProcessStat,
		isXray:           processIsXray,
		readConfig:       os.ReadFile,
		inspect:          inspect,
		now:              time.Now,
		newID:            newSnapshotID,
	})
	return snap, nil
}
