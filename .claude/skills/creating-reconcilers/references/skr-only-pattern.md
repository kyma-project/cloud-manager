# SKR-Only Pattern (No Backing KCP Resource)

Use this reference when:
- The SKR resource manages other SKR-level objects (backup schedules, snapshot schedules)
- The resource does NOT create a backing KCP resource — it calls KCP clients directly
- Business logic runs in SKR, not delegated to KCP

Do NOT use if the resource creates a KCP resource — see `skr-reconciler.md`

Canonical example: `pkg/skr/gcpnfsvolumebackup/v2/` (NFS backup) and `pkg/skr/gcpnfsbackupschedule/` (backup schedule).

---

## Architecture: Shared Package + Provider Package

**Shared package** (`pkg/skr/backupschedule/`):
- `ScheduleState` interface — minimal contract for common actions
- `ScheduleCalculator` — cron/time logic with injected `clock.Clock`
- Reusable composed actions (`CheckCompleted`, `CheckSuspension`, `ValidateSchedule`, `ValidateTimes`, `CalculateOnetimeSchedule`, `CalculateRecurringSchedule`, `EvaluateNextRun`) — operate on `ScheduleState`, no provider awareness

**Provider package** (`pkg/skr/gcpnfsbackupschedule/`):
- `State` struct implementing `ScheduleState` with concrete GCP types
- Provider-specific actions (loadScope, loadSource, createBackup, etc.)

## State Definition

```go
package gcpnfsbackupschedule

type State struct {
    composed.State                          // NOT kcpcommonaction.State
    KymaRef    klog.ObjectRef
    KcpCluster composed.StateCluster
    SkrCluster composed.StateCluster

    // Common scheduling (implements backupschedule.ScheduleState)
    Scheduler      *backupschedule.ScheduleCalculator
    cronExpression *cronexpr.Expression
    nextRunTime    time.Time
    createRunDone  bool
    deleteRunDone  bool

    // Provider-specific — concrete types, no interfaces
    Scope   *cloudcontrolv1beta1.Scope
    Source  *cloudresourcesv1beta1.GcpNfsVolume
    Backups []*cloudresourcesv1beta1.GcpNfsVolumeBackup
}

// Implement backupschedule.ScheduleState interface
func (s *State) ObjAsBackupSchedule() backupschedule.BackupSchedule { ... }
func (s *State) GetScheduleCalculator() *backupschedule.ScheduleCalculator { ... }
func (s *State) GetCronExpression() *cronexpr.Expression { ... }
func (s *State) SetCronExpression(e *cronexpr.Expression) { ... }
```

## Action Composition

```go
func (r *Reconciler) newAction() composed.Action {
    return composed.ComposeActionsNoName(
        feature.LoadFeatureContextFromObj(&cloudresourcesv1beta1.GcpNfsBackupSchedule{}),
        composed.LoadObj,
        actions.AddCommonFinalizer(),
        composed.If(
            composed.NotMarkedForDeletionPredicate,
            composed.ComposeActionsNoName(
                // Common scheduling actions from shared package
                backupschedule.CheckCompleted,
                backupschedule.CheckSuspension,
                backupschedule.ValidateSchedule,
                backupschedule.ValidateTimes,
                backupschedule.CalculateOnetimeSchedule,
                backupschedule.CalculateRecurringSchedule,
                backupschedule.EvaluateNextRun,
                // Provider-specific actions
                loadScope,
                loadSource,
                loadBackups,
                createBackup,
                deleteBackups,
                setStatusToActive,
            ),
        ),
        composed.If(
            composed.MarkedForDeletionPredicate,
            composed.ComposeActionsNoName(
                loadBackups,
                deleteCascade,
                actions.RemoveCommonFinalizer(),
            ),
        ),
        composed.StopAndForgetAction,
    )
}
```

## Clock Injection

```go
// State factory accepts clock
func NewReconciler(kymaRef klog.ObjectRef, ..., clk clock.Clock) Reconciler { ... }

// Production: clock.RealClock{} passed by controller setup
// Tests: clocktesting.NewFakeClock(time.Now()) (k8s.io/utils/clock/testing) — advance with fakeClock.Step(duration)
```

```go
// In suite_test.go
var testFakeClock = clocktesting.NewFakeClock(time.Now())

// In BeforeSuite
Expect(SetupReconciler(infra.Registry(), env, testFakeClock)).NotTo(HaveOccurred())

// In test — advance time past scheduled run
testFakeClock.Step(2 * time.Minute)
```

## Example Files

| Component | File |
|-----------|------|
| Shared state interface | `pkg/skr/backupschedule/schedule_state.go` |
| Shared `BackupSchedule` interface | `pkg/skr/backupschedule/backupschedule.go` |
| Shared actions | `pkg/skr/backupschedule/checkCompleted.go`, `evaluateNextRun.go`, ... |
| Provider state | `pkg/skr/gcpnfsbackupschedule/state.go` |
| Provider reconciler | `pkg/skr/gcpnfsbackupschedule/reconciler.go` |
