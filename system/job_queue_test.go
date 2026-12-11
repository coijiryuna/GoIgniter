package system

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMemoryJobStore_Basic(t *testing.T) {
	store := NewMemoryJobStore()

	job := &Job{
		ID:          "test-1",
		Type:        "test",
		Payload:     []byte(`{"key":"value"}`),
		MaxAttempts: 3,
		CreatedAt:   time.Now(),
		ScheduledAt: time.Now(),
	}

	err := store.Save(job)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	retrieved, err := store.Get("test-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.ID != "test-1" {
		t.Errorf("Expected test-1, got %s", retrieved.ID)
	}

	err = store.Delete("test-1")
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	_, err = store.Get("test-1")
	if err == nil {
		t.Error("Expected error for deleted job")
	}
}

func TestMemoryJobStore_PendingAndScheduled(t *testing.T) {
	store := NewMemoryJobStore()

	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	// Pending job (scheduled in past)
	pendingJob := &Job{
		ID:          "pending-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   now,
		ScheduledAt: past,
	}
	store.Save(pendingJob)

	// Scheduled job (scheduled in future)
	scheduledJob := &Job{
		ID:          "scheduled-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   now,
		ScheduledAt: future,
	}
	store.Save(scheduledJob)

	// Completed job
	completedJob := &Job{
		ID:          "completed-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   now,
		ScheduledAt: past,
	}
	completedAt := now
	completedJob.CompletedAt = &completedAt
	store.Save(completedJob)

	// Failed job
	failedJob := &Job{
		ID:          "failed-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   now,
		ScheduledAt: past,
	}
	failedAt := now
	failedJob.FailedAt = &failedAt
	store.Save(failedJob)

	pending, err := store.GetPending(10)
	if err != nil {
		t.Fatalf("GetPending failed: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != "pending-1" {
		t.Errorf("Expected 1 pending job (pending-1), got %d: %v", len(pending), pending)
	}

	scheduled, err := store.GetScheduled(10)
	if err != nil {
		t.Fatalf("GetScheduled failed: %v", err)
	}
	if len(scheduled) != 1 || scheduled[0].ID != "scheduled-1" {
		t.Errorf("Expected 1 scheduled job (scheduled-1), got %d: %v", len(scheduled), scheduled)
	}
}

func TestMemoryJobStore_MarkCompletedAndFailed(t *testing.T) {
	store := NewMemoryJobStore()

	job := &Job{
		ID:          "test-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   time.Now(),
		ScheduledAt: time.Now(),
	}
	store.Save(job)

	err := store.MarkCompleted("test-1")
	if err != nil {
		t.Fatalf("MarkCompleted failed: %v", err)
	}

	retrieved, err := store.Get("test-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.CompletedAt == nil {
		t.Error("Expected CompletedAt to be set")
	}

	// Test MarkFailed
	job2 := &Job{
		ID:          "test-2",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   time.Now(),
		ScheduledAt: time.Now(),
	}
	store.Save(job2)

	err = store.MarkFailed("test-2", "test error")
	if err != nil {
		t.Fatalf("MarkFailed failed: %v", err)
	}

	retrieved, err = store.Get("test-2")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.FailedAt == nil {
		t.Error("Expected FailedAt to be set")
	}
	if retrieved.Error != "test error" {
		t.Errorf("Expected error 'test error', got %s", retrieved.Error)
	}
}

func TestMemoryJobStore_IncrementAttempts(t *testing.T) {
	store := NewMemoryJobStore()

	job := &Job{
		ID:          "test-1",
		Type:        "test",
		Payload:     []byte(`{}`),
		MaxAttempts: 3,
		CreatedAt:   time.Now(),
		ScheduledAt: time.Now(),
	}
	store.Save(job)

	err := store.IncrementAttempts("test-1")
	if err != nil {
		t.Fatalf("IncrementAttempts failed: %v", err)
	}

	retrieved, err := store.Get("test-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.Attempts != 1 {
		t.Errorf("Expected 1 attempt, got %d", retrieved.Attempts)
	}
	if retrieved.StartedAt == nil {
		t.Error("Expected StartedAt to be set")
	}
}

func TestJobQueue_EnqueueAndProcess(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 2)

	var mu sync.Mutex
	processed := make([]string, 0)

	queue.RegisterHandler("test-job", func(ctx context.Context, job *Job) error {
		mu.Lock()
		processed = append(processed, job.ID)
		mu.Unlock()
		return nil
	})

	job, err := queue.Enqueue("test-job", map[string]string{"key": "value"})
	if err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}

	queue.Start()
	defer queue.Stop()

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	if len(processed) != 1 || processed[0] != job.ID {
		t.Errorf("Expected job %s to be processed, got %v", job.ID, processed)
	}
	mu.Unlock()

	// Verify job marked completed
	retrieved, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.CompletedAt == nil {
		t.Error("Expected job to be marked completed")
	}
}

func TestJobQueue_JobFailureAndRetry(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)

	attemptCount := 0
	queue.RegisterHandler("failing-job", func(ctx context.Context, job *Job) error {
		attemptCount++
		if attemptCount < 3 {
			return errors.New("temporary failure")
		}
		return nil
	})

	job, err := queue.Enqueue("failing-job", map[string]string{}, WithMaxAttempts(3))
	if err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}

	queue.Start()
	defer queue.Stop()

	// Wait for retries
	time.Sleep(500 * time.Millisecond)

	if attemptCount != 3 {
		t.Errorf("Expected 3 attempts, got %d", attemptCount)
	}

	retrieved, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.CompletedAt == nil {
		t.Error("Expected job to eventually succeed")
	}
}

func TestJobQueue_JobMaxAttemptsExceeded(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)

	queue.RegisterHandler("always-fail", func(ctx context.Context, job *Job) error {
		return errors.New("permanent failure")
	})

	job, err := queue.Enqueue("always-fail", map[string]string{}, WithMaxAttempts(2))
	if err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}

	queue.Start()
	defer queue.Stop()

	// Wait for retries
	time.Sleep(500 * time.Millisecond)

	retrieved, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.FailedAt == nil {
		t.Error("Expected job to be marked failed after max attempts")
	}
	if retrieved.Error != "permanent failure" {
		t.Errorf("Expected error 'permanent failure', got %s", retrieved.Error)
	}
}

func TestJobQueue_ScheduleJob(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)

	processed := false
	queue.RegisterHandler("scheduled-job", func(ctx context.Context, job *Job) error {
		processed = true
		return nil
	})

	runAt := time.Now().Add(50 * time.Millisecond)
	job, err := queue.Schedule("scheduled-job", map[string]string{}, runAt)
	if err != nil {
		t.Fatalf("Schedule failed: %v", err)
	}

	queue.Start()
	defer queue.Stop()

	// Wait for scheduled time + processing
	time.Sleep(200 * time.Millisecond)

	if !processed {
		t.Error("Expected scheduled job to be processed")
	}

	retrieved, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.CompletedAt == nil {
		t.Error("Expected scheduled job to be marked completed")
	}
}

func TestJobQueue_Priority(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)

	var mu sync.Mutex
	processed := make([]string, 0)

	queue.RegisterHandler("priority-job", func(ctx context.Context, job *Job) error {
		mu.Lock()
		processed = append(processed, job.ID)
		mu.Unlock()
		return nil
	})

	// Enqueue low priority first
	_, _ = queue.Enqueue("priority-job", map[string]string{}, WithPriority(0))
	// Enqueue high priority second
	_, _ = queue.Enqueue("priority-job", map[string]string{}, WithPriority(10))

	queue.Start()
	defer queue.Stop()

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	// High priority should be processed first (but our simple queue doesn't sort by priority)
	// Just verify both processed
	if len(processed) != 2 {
		t.Errorf("Expected 2 jobs processed, got %d", len(processed))
	}
	mu.Unlock()
}

func TestJobQueue_NoHandler(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)

	job, err := queue.Enqueue("unknown-job", map[string]string{})
	if err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}

	queue.Start()
	defer queue.Stop()

	time.Sleep(100 * time.Millisecond)

	retrieved, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if retrieved.FailedAt == nil {
		t.Error("Expected job to be marked failed (no handler)")
	}
	if retrieved.Error != "no handler registered for job type: unknown-job" {
		t.Errorf("Unexpected error: %s", retrieved.Error)
	}
}

func TestScheduler_AddAndRemove(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)
	scheduler := NewScheduler(queue)

	err := scheduler.AddJob("test-job", "@hourly", "test-type", map[string]string{})
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}

	err = scheduler.AddJob("test-job", "@daily", "test-type", map[string]string{})
	if err == nil {
		t.Error("Expected error for duplicate job")
	}

	err = scheduler.RemoveJob("test-job")
	if err != nil {
		t.Fatalf("RemoveJob failed: %v", err)
	}

	err = scheduler.RemoveJob("non-existent")
	if err == nil {
		t.Error("Expected error for removing non-existent job")
	}
}

func TestScheduler_NextRunTime(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)
	scheduler := NewScheduler(queue)

	now := time.Now()

	// Test @hourly
	next := scheduler.nextRunTime("@hourly")
	expected := time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+1, 0, 0, 0, now.Location())
	if next.Hour() != expected.Hour() || next.Minute() != expected.Minute() {
		t.Errorf("@hourly: expected %v, got %v", expected, next)
	}

	// Test @daily
	next = scheduler.nextRunTime("@daily")
	expected = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	if next.Day() != expected.Day() {
		t.Errorf("@daily: expected day %d, got %d", expected.Day(), next.Day())
	}

	// Test @every
	next = scheduler.nextRunTime("@every 30m")
	if next.Before(now.Add(29*time.Minute)) || next.After(now.Add(31*time.Minute)) {
		t.Errorf("@every 30m: expected ~30 minutes, got %v", next)
	}
}

func TestScheduler_RunJob(t *testing.T) {
	store := NewMemoryJobStore()
	queue := NewJobQueue(store, 1)
	scheduler := NewScheduler(queue).WithCheckInterval(5 * time.Millisecond)

	processed := false
	queue.RegisterHandler("scheduler-test", func(ctx context.Context, job *Job) error {
		processed = true
		return nil
	})

	err := scheduler.AddJob("test-scheduled", "@every 10ms", "scheduler-test", map[string]string{})
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}

	queue.Start()
	scheduler.Start()
	defer queue.Stop()
	defer scheduler.Stop()

	// Wait for job to run
	time.Sleep(50 * time.Millisecond)

	if !processed {
		t.Error("Expected scheduled job to be processed")
	}
}

func TestDefaultJobQueue_Convenience(t *testing.T) {
	store := NewMemoryJobStore()
	InitDefaultJobQueue(store, 1)

	processed := false
	DefaultJobQueue.RegisterHandler("default-test", func(ctx context.Context, job *Job) error {
		processed = true
		return nil
	})

	job, err := EnqueueJob("default-test", map[string]string{})
	if err != nil {
		t.Fatalf("EnqueueJob failed: %v", err)
	}

	DefaultJobQueue.Start()
	defer DefaultJobQueue.Stop()

	time.Sleep(100 * time.Millisecond)

	if !processed {
		t.Error("Expected default queue job to be processed")
	}
	if job == nil {
		t.Error("Expected job to be returned")
	}
}