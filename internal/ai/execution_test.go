package ai

import (
	"strings"
	"testing"
	"time"
)

func TestExecutionRejectsDuplicateLeaseAndFencesPreviousAttempt(t *testing.T) {
	now := time.Unix(100, 0)
	first, current, started, err := PrepareExecution(Job{ID: "job", Status: JobQueued}, Execution{}, strings.Repeat("a", 64), true, now)
	if err != nil || !started || first.Attempts != 1 {
		t.Fatal(first, current, started, err)
	}
	if _, _, _, err := PrepareExecution(first, current, current.Key, true, now); err == nil {
		t.Fatal("the same lease started another execution")
	}
	if _, _, _, err := PrepareExecution(first, current, strings.Repeat("b", 64), false, now); err == nil {
		t.Fatal("a local duplicate replaced an active execution")
	}
	next, replacement, started, err := PrepareExecution(first, current, strings.Repeat("b", 64), true, now.Add(time.Minute))
	if err != nil || !started || next.Attempts != 2 || ExecutionMatches(next, replacement, current) {
		t.Fatal("a replacement lease did not fence the previous attempt", next, replacement, err)
	}
	if _, err := PrepareExecutionSuccess(next, replacement, current, map[string]any{"text": "old"}, 1, now); err == nil {
		t.Fatal("a previous attempt wrote its result")
	}
	output := map[string]any{"text": "new", "nested": map[string]any{"value": "original"}}
	done, err := PrepareExecutionSuccess(next, replacement, replacement, output, 1, now)
	if err != nil || done.Status != JobSucceeded || done.CompletedAt == nil {
		t.Fatal(done, err)
	}
	output["nested"].(map[string]any)["value"] = "changed"
	if done.Output["nested"].(map[string]any)["value"] != "original" {
		t.Fatal("the provider retained a mutable result reference")
	}
	unchanged, execution, started, err := PrepareExecution(done, replacement, strings.Repeat("c", 64), true, now)
	if err != nil || started || unchanged.Attempts != 2 || execution != replacement {
		t.Fatal("a terminal replay modified the execution", unchanged, execution, err)
	}
}

func TestExecutionRetryAndCancellationRejectLateCompletion(t *testing.T) {
	now := time.Unix(100, 0)
	job, execution, _, err := PrepareExecution(Job{Status: JobQueued}, Execution{}, strings.Repeat("a", 64), true, now)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := PrepareExecutionFailure(job, execution, execution, "temporary failure", true, "next", "model", now)
	if err != nil || retry.Status != JobQueued || retry.Attempts != 1 || retry.StartedAt != nil {
		t.Fatal(retry, err)
	}
	if _, _, _, err := PrepareExecution(retry, execution, execution.Key, true, now); err == nil {
		t.Fatal("a completed attempt retried under its previous lease")
	}
	canceled, err := PrepareCancellation(job, now)
	if err != nil || canceled.Status != JobCanceled {
		t.Fatal(canceled, err)
	}
	if _, err := PrepareExecutionSuccess(canceled, execution, execution, map[string]any{"text": "late"}, 1, now); err == nil {
		t.Fatal("a canceled job accepted a late provider result")
	}
	if _, err := PrepareCancellation(canceled, now); err == nil {
		t.Fatal("terminal cancellation was accepted again")
	}
}

func TestJobTransitionKeepsOriginalRequestAndTerminalResultImmutable(t *testing.T) {
	job := Job{ID: "job", OwnerID: "owner", Status: JobRunning, Attempts: 1, Cost: 3, RequestKey: "original", Input: map[string]any{"prompt": "original"}}
	changed := job
	changed.RequestKey = "replacement"
	if err := ValidateTransition(job, changed); err == nil {
		t.Fatal("an original request key was replaced")
	}
	changed = job
	changed.Cost = 0
	if err := ValidateTransition(job, changed); err == nil {
		t.Fatal("an active job rewrote its reserved cost")
	}
	changed = job
	changed.Status = JobSucceeded
	if err := ValidateTransition(job, changed); err != nil {
		t.Fatal(err)
	}
	job = changed
	changed.Output = map[string]any{"text": "changed later"}
	if err := ValidateTransition(job, changed); err == nil {
		t.Fatal("a terminal result was changed")
	}
}
