package app

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func awaitReplacementLeaseDiagnostic(t *testing.T, run *runningGeneration, service *Service, connection *pgx.Conn, original ai.Job, leaseToken string, providerCalls func() int) generationRunResult {
	t.Helper()
	started := time.Now()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	startingGoroutines := runtime.NumGoroutine()
	var startingMemory runtime.MemStats
	runtime.ReadMemStats(&startingMemory)
	logRuntime := func() {
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		t.Logf("replacement lease runtime: goroutines=%d->%d heap=%d->%dKiB allocations=%dKiB collections=%d pause=%s", startingGoroutines, runtime.NumGoroutine(), startingMemory.HeapAlloc>>10, memory.HeapAlloc>>10, (memory.TotalAlloc-startingMemory.TotalAlloc)>>10, memory.NumGC-startingMemory.NumGC, time.Duration(memory.PauseTotalNs-startingMemory.PauseTotalNs))
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var timeline []string
	previous := ""
	observe := func() {
		state := fmt.Sprintf("providerCalls=%d gate=%d", providerCalls(), len(service.mutationGate))
		if service.mu.TryRLock() {
			if job := service.jobsByID[original.ID]; job != nil {
				state += fmt.Sprintf(" job=%s/%d/%d/%s executionAttempt=%d dirty=%t conflict=%t unknown=%t rollback=%t", job.Status, job.Attempts, job.Progress, job.Stage, service.jobExecutions[job.ID].Attempt, service.dirty, service.stateConflict, service.stateCommitUnconfirmed, service.pendingKnownRollback)
			}
			service.mu.RUnlock()
		} else {
			state += " stateMutexBusy=true"
		}
		if service.persistMu.TryLock() {
			service.persistMu.Unlock()
		} else {
			state += " persistMutexBusy=true"
		}
		if state != previous && len(timeline) < 64 {
			timeline = append(timeline, fmt.Sprintf("%dms %s", time.Since(started).Milliseconds(), state))
			previous = state
		}
	}
	observe()
	for {
		select {
		case result := <-run.done:
			run.awaited = true
			observe()
			logRuntime()
			t.Logf("replacement lease finished in %s; wait timeline: %s", time.Since(started).Round(time.Millisecond), strings.Join(timeline, "; "))
			return result
		case <-ticker.C:
			observe()
		case <-timer.C:
			observe()
			logRuntime()
			t.Logf("replacement lease exceeded the 10s diagnostic wait; goroutines=%d; timeline: %s", runtime.NumGoroutine(), strings.Join(timeline, "; "))
			logReplacementLeaseTimeout(t, service, connection, original, leaseToken)
			t.Fatal("isolated generation did not finish")
			return generationRunResult{}
		}
	}
}

func logReplacementLeaseTimeout(t *testing.T, service *Service, connection *pgx.Conn, original ai.Job, leaseToken string) {
	t.Helper()
	// Failure diagnostics expose execution state, never inputs, outputs, hashes or credentials.
	stack := make([]byte, 256<<10)
	stack = stack[:runtime.Stack(stack, true)]
	loopNames := []string{"worker", "persistentWorker", "persistenceLoop", "deletionLoop", "schedulerLoop", "assetCleanupLoop", "generatedFileCleanupLoop", "externalNotificationLoop"}
	loopCounts := make(map[string]int, len(loopNames))
	for _, group := range strings.Split(string(stack), "\n\n") {
		for _, name := range loopNames {
			if strings.Contains(group, "internal/app.(*Service)."+name+"(") {
				loopCounts[name]++
			}
		}
	}
	t.Logf("replacement lease background loop counts: %v", loopCounts)
	if service.mu.TryRLock() {
		bodyCount := 0
		for _, artwork := range service.artworks {
			if artwork != nil && len(artwork.Body) > 0 {
				bodyCount++
			}
		}
		t.Logf("replacement lease snapshot workload: works=%d artworks=%d artworkBodies=%d jobs=%d", len(service.works), len(service.artworks), bodyCount, len(service.jobsByID))
		service.mu.RUnlock()
	}
	count := 0
	for _, group := range strings.Split(string(stack), "\n\n") {
		if !strings.Contains(group, "internal/app.(*Service).processJobContext") && !strings.Contains(group, "internal/app.(*Service).ProcessLeasedJob") && !strings.Contains(group, "internal/app.(*Service).persistenceLoop") && !strings.Contains(group, "internal/app.(*Service).generatedFileCleanupLoop") {
			continue
		}
		if len(group) > 4096 {
			group = group[:4096]
		}
		t.Logf("replacement lease blocked stack:\n%s", group)
		count++
		if count == 8 {
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var schema string
	if err := connection.QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_app_") {
		t.Log("replacement lease SQL diagnostic refused an unconfirmed isolated schema")
		return
	}
	tx, err := connection.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Logf("replacement lease SQL diagnostic transaction failed: %T", err)
		return
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", original.OwnerID); err != nil {
		t.Logf("replacement lease SQL diagnostic owner context failed: %T", err)
		return
	}
	executionKey, _ := database.WorkerExecutionKey(database.WithWorkerLease(ctx, original.ID, leaseToken))
	var jobStatus, jobStage, queueStatus, actorStatus, actorRole, snapshotStatus, snapshotStage string
	var jobAttempts, jobProgress, queueAttempts, snapshotAttempts, executionAttempt int
	var bound, leaseCurrent, leaseValid, executionCurrent, actorDeleted, actorHasOrg bool
	var revision int64
	err = tx.QueryRow(ctx, `SELECT g.status,g.stage,g.attempts,g.progress,g.execution_attempt,g.creative_source_stamp<>'',g.execution_key=$3,
 t.status,t.attempts,t.worker_id=$2,COALESCE(t.lease_until>clock_timestamp(),false),
 u.status,u.role,u.deleted_at IS NOT NULL,u.organization_id IS NOT NULL,
 a.state_revision,COALESCE(a.payload#>>ARRAY['jobsById',$1,'status'],''),COALESCE(a.payload#>>ARRAY['jobsById',$1,'stage'],''),COALESCE((a.payload#>>ARRAY['jobsById',$1,'attempts'])::integer,0)
 FROM generation_jobs g JOIN async_worker_tasks t ON t.id=g.id JOIN users u ON u.id=g.owner_id JOIN application_state a ON a.id='default' WHERE g.id=$1`, original.ID, leaseToken, executionKey).Scan(
		&jobStatus, &jobStage, &jobAttempts, &jobProgress, &executionAttempt, &bound, &executionCurrent,
		&queueStatus, &queueAttempts, &leaseCurrent, &leaseValid, &actorStatus, &actorRole, &actorDeleted, &actorHasOrg,
		&revision, &snapshotStatus, &snapshotStage, &snapshotAttempts)
	if err != nil {
		t.Logf("replacement lease SQL diagnostic state read failed: %T", err)
	} else {
		t.Logf("replacement lease committed SQL: job=%s/%d/%d/%s executionAttempt=%d sourceBound=%t executionCurrent=%t queue=%s/%d leaseCurrent=%t leaseValid=%t actor=%s/%s deleted=%t hasOrg=%t snapshot=%s/%d/%s revision=%d", jobStatus, jobAttempts, jobProgress, jobStage, executionAttempt, bound, executionCurrent, queueStatus, queueAttempts, leaseCurrent, leaseValid, actorStatus, actorRole, actorDeleted, actorHasOrg, snapshotStatus, snapshotAttempts, snapshotStage, revision)
	}
	rows, err := tx.Query(ctx, `SELECT p.pid,p.state,COALESCE(p.wait_event_type,''),COALESCE(p.wait_event,''),cardinality(pg_blocking_pids(p.pid)),
 COALESCE((extract(epoch FROM (clock_timestamp()-p.xact_start))*1000)::bigint,0),
 CASE WHEN p.query ILIKE '%pg_advisory_xact_lock%' THEN 'state commit lock'
 WHEN p.query ILIKE '%generated_file_intents%' THEN 'generated file intent'
 WHEN p.query ILIKE '%generation_jobs%' THEN 'generation projection'
 WHEN p.query ILIKE '%point_ledger%' THEN 'point ledger'
 WHEN p.query ILIKE '%application_state%' THEN 'application state'
 ELSE split_part(ltrim(p.query),' ',1) END
 FROM pg_stat_activity p WHERE p.pid<>pg_backend_pid() AND EXISTS(
 SELECT 1 FROM pg_locks l JOIN pg_class c ON c.oid=l.relation JOIN pg_namespace n ON n.oid=c.relnamespace WHERE l.pid=p.pid AND n.nspname=current_schema())
 ORDER BY p.xact_start NULLS LAST,p.pid LIMIT 8`)
	if err != nil {
		t.Logf("replacement lease SQL wait diagnostic failed: %T", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var pid, blockers int
		var state, waitType, waitEvent, step string
		var age int64
		if err := rows.Scan(&pid, &state, &waitType, &waitEvent, &blockers, &age, &step); err != nil {
			t.Logf("replacement lease SQL wait diagnostic row failed: %T", err)
			return
		}
		t.Logf("replacement lease SQL backend: pid=%d state=%s wait=%s/%s blockers=%d transactionAge=%dms step=%s", pid, state, waitType, waitEvent, blockers, age, step)
	}
}
