package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type generationProviderFunc func(context.Context, ai.GenerateRequest) (json.RawMessage, error)

func (f generationProviderFunc) Generate(ctx context.Context, input ai.GenerateRequest) (json.RawMessage, error) {
	return f(ctx, input)
}

type speechProviderFunc func(context.Context, ai.SpeechRequest) (ai.SpeechResult, error)

func (f speechProviderFunc) Synthesize(ctx context.Context, input ai.SpeechRequest) (ai.SpeechResult, error) {
	return f(ctx, input)
}

type runningGeneration struct {
	done    chan generationRunResult
	awaited bool
	cancel  context.CancelFunc
}

type generationRunResult struct {
	job *ai.Job
	err error
}

func beginGeneration(t *testing.T, service *Service, jobID, token string, release func()) *runningGeneration {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	run := &runningGeneration{done: make(chan generationRunResult, 1), cancel: cancel}
	go func() {
		job, err := service.ProcessLeasedJob(ctx, jobID, token)
		run.done <- generationRunResult{job, err}
	}()
	t.Cleanup(func() {
		cancel()
		release()
		if !run.awaited {
			select {
			case <-run.done:
			case <-time.After(2 * time.Second):
				t.Error("isolated generation did not stop during cleanup")
			}
		}
	})
	return run
}

func (r *runningGeneration) await(t *testing.T) generationRunResult {
	t.Helper()
	select {
	case result := <-r.done:
		r.awaited = true
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("isolated generation did not finish")
		return generationRunResult{}
	}
}

func controlledRelease() (<-chan struct{}, func()) {
	held := make(chan struct{})
	var once sync.Once
	return held, func() { once.Do(func() { close(held) }) }
}

func awaitProvider(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("generation did not reach the isolated provider")
	}
}

func awaitRunningProvider(t *testing.T, entered <-chan struct{}, run *runningGeneration) {
	t.Helper()
	select {
	case <-entered:
	case result := <-run.done:
		run.awaited = true
		status := "no job"
		if result.job != nil {
			status = result.job.Status
		}
		t.Fatal("isolated generation stopped before its provider", status, result.err)
	case <-time.After(10 * time.Second):
		t.Fatal("isolated parallel generation did not enter its provider")
	}
}

func queuedGeneration(t *testing.T, service *Service, input ai.CreateJobInput) (*ai.Job, *database.WorkerTask) {
	t.Helper()
	ctx := context.Background()
	owner := generationOwner(t, service)
	if work := service.works[input.WorkID]; work != nil {
		owner = work.OwnerID
	}
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, input)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	claimed, err := service.stateStore.(*database.StateStore).ClaimWorkerTask(ctx, "plan-test", time.Minute)
	if err != nil || claimed == nil || claimed.ID != job.ID {
		t.Fatal("isolated job was not claimed", claimed, err)
	}
	return job, claimed
}

func generationBook(t *testing.T, service *Service) (string, string) {
	t.Helper()
	owner := generationOwner(t, service)
	for id, work := range service.works {
		if work.OwnerID == owner && work.Type == "book" && service.documents[id] != nil && len(service.documents[id].Pages) >= 2 {
			return id, service.documents[id].Pages[0].ID
		}
	}
	t.Fatal("two-page generation source fixture missing")
	return "", ""
}

func TestPostgresProviderWaitDoesNotBlockSaveAndLateTargetEditIsPreserved(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	workID, pageID := generationBook(t, service)
	held, release := controlledRelease()
	entered := make(chan struct{}, 1)
	service.aiProvider = generationProviderFunc(func(ctx context.Context, input ai.GenerateRequest) (json.RawMessage, error) {
		if input.JobID == "" || input.Parameters["pageId"] != pageID {
			t.Error("generation plan lost job or target context")
		}
		entered <- struct{}{}
		select {
		case <-held:
			return json.RawMessage(`{"images":["https://example.invalid/provider-image.png"]}`), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	job, lease := queuedGeneration(t, service, ai.CreateJobInput{WorkID: workID, Capability: ai.CapPageImage, Prompt: "隔离页面生成", Parameters: map[string]any{"pageId": pageID}})
	run := beginGeneration(t, service, job.ID, lease.WorkerID, release)
	awaitProvider(t, entered)
	document, err := service.GetDocument(job.OwnerID, workID)
	if err != nil {
		t.Fatal(err)
	}
	background := "https://example.invalid/author-new-background.png"
	document.Pages[0].Background = background
	saved := make(chan error, 1)
	go func() { _, err := service.SaveDocument(job.OwnerID, workID, *document); saved <- err }()
	select {
	case err := <-saved:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		release()
		<-saved
		t.Fatal("a pending provider request blocked an unrelated database save")
	}
	release()
	result := run.await(t)
	actual, err := service.GetDocument(job.OwnerID, workID)
	if result.err != nil || result.job.Status != ai.JobFailed || err != nil || actual.Pages[0].Background != background {
		t.Fatal("a late provider result overwrote the author's new target", result.job, actual, result.err, err)
	}
	view, err := service.stateStore.(*database.StateStore).LoadAccountLedger(context.Background(), job.OwnerID)
	if err != nil || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 0 {
		t.Fatal("source conflict did not release its original reservation", view, err)
	}
}

func TestPostgresDifferentPageGenerationsMergeAndSettleIndependently(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	workID, _ := generationBook(t, service)
	pageIDs := []string{service.documents[workID].Pages[0].ID, service.documents[workID].Pages[1].ID}
	held, release := controlledRelease()
	entered := make(chan struct{}, 2)
	service.aiProvider = generationProviderFunc(func(ctx context.Context, input ai.GenerateRequest) (json.RawMessage, error) {
		entered <- struct{}{}
		select {
		case <-held:
			body, _ := json.Marshal(map[string]any{"images": []string{"https://example.invalid/" + input.Parameters["pageId"].(string) + ".png"}})
			return body, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	var runs []*runningGeneration
	var jobs []*ai.Job
	for _, pageID := range pageIDs {
		job, lease := queuedGeneration(t, service, ai.CreateJobInput{WorkID: workID, Capability: ai.CapPageImage, Prompt: "不同页并行生成", Parameters: map[string]any{"pageId": pageID}})
		jobs = append(jobs, job)
		run := beginGeneration(t, service, job.ID, lease.WorkerID, release)
		runs = append(runs, run)
		// 每个任务确认进入供应商后再准备下一个，两个请求仍同时阻塞在原释放信号上。
		awaitRunningProvider(t, entered, run)
	}
	release()
	for _, run := range runs {
		result := run.await(t)
		if result.err != nil || result.job.Status != ai.JobSucceeded {
			t.Fatal("different page results conflicted", result.job, result.err)
		}
	}
	document, err := service.GetDocument(jobs[0].OwnerID, workID)
	if err != nil || document.Pages[0].Background != "https://example.invalid/"+pageIDs[0]+".png" || document.Pages[1].Background != "https://example.invalid/"+pageIDs[1]+".png" {
		t.Fatal("one page result replaced the other", document, err)
	}
	view, err := service.stateStore.(*database.StateStore).LoadAccountLedger(context.Background(), jobs[0].OwnerID)
	if err != nil || view.Account.Held != 0 || countJobLedger(view.Ledger, jobs[0].ID, billing.LedgerSettle) != 1 || countJobLedger(view.Ledger, jobs[1].ID, billing.LedgerSettle) != 1 {
		t.Fatal("parallel page reservations did not settle independently", view, err)
	}
}

func TestPostgresSpeechCanBeCanceledDuringProviderWaitWithoutSavingLateAudio(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	held, release := controlledRelease()
	entered := make(chan struct{}, 1)
	service.speechProvider = speechProviderFunc(func(ctx context.Context, _ ai.SpeechRequest) (ai.SpeechResult, error) {
		entered <- struct{}{}
		select {
		case <-held:
			return ai.SpeechResult{Body: localNarrationWAV("取消的旁白", 1), MimeType: "audio/wav"}, nil
		case <-ctx.Done():
			return ai.SpeechResult{}, ctx.Err()
		}
	})
	job, lease := queuedGeneration(t, service, ai.CreateJobInput{Capability: ai.CapTTS, Prompt: "取消的旁白"})
	run := beginGeneration(t, service, job.ID, lease.WorkerID, release)
	awaitProvider(t, entered)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := service.runStateStep(ctx, func() error { _, err := service.CancelJob(job.OwnerID, job.ID); return err }); err != nil {
		t.Fatal("speech provider wait blocked cancellation", err)
	}
	release()
	result := run.await(t)
	if result.err != nil || result.job.Status != ai.JobCanceled || len(result.job.Output) != 0 {
		t.Fatal("late audio revived a canceled job", result.job, result.err)
	}
	view, err := service.stateStore.(*database.StateStore).LoadAccountLedger(context.Background(), job.OwnerID)
	if err != nil || view.Account.Held != 0 || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 0 {
		t.Fatal("canceled speech did not release its reservation exactly once", view, err)
	}
}

func TestPostgresReplacementLeaseFencesAProviderReplyFromPreviousAttempt(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	held, release := controlledRelease()
	entered := make(chan struct{}, 1)
	var mu sync.Mutex
	calls := 0
	service.aiProvider = generationProviderFunc(func(ctx context.Context, _ ai.GenerateRequest) (json.RawMessage, error) {
		mu.Lock()
		calls++
		attempt := calls
		mu.Unlock()
		if attempt == 1 {
			entered <- struct{}{}
			select {
			case <-held:
				return json.RawMessage(`{"text":"previous attempt"}`), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return json.RawMessage(`{"text":"replacement attempt"}`), nil
	})
	job, lease := queuedGeneration(t, service, ai.CreateJobInput{Capability: ai.CapText, Prompt: "旧租约结果不得落库"})
	oldRun := beginGeneration(t, service, job.ID, lease.WorkerID, release)
	awaitProvider(t, entered)
	if _, err := connection.Exec(context.Background(), "UPDATE async_worker_tasks SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", job.ID); err != nil {
		t.Fatal(err)
	}
	queue := service.stateStore.(*database.StateStore)
	replacement, err := queue.ClaimWorkerTask(context.Background(), "replacement-worker", time.Minute)
	if err != nil || replacement == nil || replacement.ID != job.ID {
		t.Fatal(replacement, err)
	}
	newRun := beginGeneration(t, service, job.ID, replacement.WorkerID, func() {})
	result := awaitReplacementLeaseDiagnostic(t, newRun, service, connection, *job, replacement.WorkerID, func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	})
	if result.err != nil || result.job.Attempts != 2 || result.job.Output["text"] != "replacement attempt" {
		t.Fatal("replacement lease did not finish its own attempt", result.job, result.err)
	}
	release()
	old := oldRun.await(t)
	if !errors.Is(old.err, database.ErrWorkerLeaseLost) {
		t.Fatal("the previous lease acknowledged a late provider response", old.job, old.err)
	}
	view, err := queue.LoadAccountLedger(context.Background(), job.OwnerID)
	if err != nil || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 1 {
		t.Fatal("a stale provider response settled the reservation again", view, err)
	}
}

func TestPostgresLocalFallbackDoesNotReportFailedGatewayAsHealthy(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	service.cfg.AIGatewayURL = "https://gateway.example.invalid"
	service.aiProvider = generationProviderFunc(func(context.Context, ai.GenerateRequest) (json.RawMessage, error) {
		return nil, errors.New("isolated upstream failure")
	})
	job, lease := queuedGeneration(t, service, ai.CreateJobInput{Capability: ai.CapText, Prompt: "上游失败后的本地降级"})
	result, err := service.ProcessLeasedJob(context.Background(), job.ID, lease.WorkerID)
	if err != nil || result.Status != ai.JobSucceeded || result.Output["text"] == nil {
		t.Fatal("local fallback did not preserve the generation workflow", result, err)
	}
	service.mu.RLock()
	provider := service.providers[job.Provider]
	failed := provider != nil && provider.CircuitFailures > 0
	service.mu.RUnlock()
	if !failed {
		t.Fatal("a failed provider was reported successful because local fallback completed")
	}
}
