package system

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Job represents a background job.
type Job struct {
	ID        string
	Type      string
	Payload   []byte
	Priority  int
	Attempts  int
	MaxAttempts int
	CreatedAt time.Time
	ScheduledAt time.Time
	StartedAt *time.Time
	CompletedAt *time.Time
	FailedAt *time.Time
	Error     string
}

// JobHandler processes a job.
type JobHandler func(ctx context.Context, job *Job) error

// JobQueue manages job processing.
type JobQueue struct {
	mu           sync.RWMutex
	handlers     map[string]JobHandler
	queue        chan *Job
	scheduled    chan *Job
	workers      int
	workerWg     sync.WaitGroup
	ctx          context.Context
	cancel       context.CancelFunc
	store        JobStore
	pollInterval time.Duration
}

// JobStore persists jobs.
type JobStore interface {
	Save(job *Job) error
	Get(id string) (*Job, error)
	Update(job *Job) error
	Delete(id string) error
	GetPending(limit int) ([]*Job, error)
	GetScheduled(limit int) ([]*Job, error)
	MarkCompleted(id string) error
	MarkFailed(id, errorMsg string) error
	IncrementAttempts(id string) error
}

// MemoryJobStore is an in-memory job store.
type MemoryJobStore struct {
	mu   sync.RWMutex
	jobs map[string]*Job
}

// NewMemoryJobStore creates a new in-memory job store.
func NewMemoryJobStore() *MemoryJobStore {
	return &MemoryJobStore{
		jobs: make(map[string]*Job),
	}
}

func (s *MemoryJobStore) Save(job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
	return nil
}

func (s *MemoryJobStore) Get(id string) (*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, errors.New("job not found")
	}
	return job, nil
}

func (s *MemoryJobStore) Update(job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
	return nil
}

func (s *MemoryJobStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, id)
	return nil
}

func (s *MemoryJobStore) GetPending(limit int) ([]*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var pending []*Job
	now := time.Now()
	for _, job := range s.jobs {
		if job.CompletedAt == nil && job.FailedAt == nil && job.ScheduledAt.Before(now) {
			if job.Attempts < job.MaxAttempts {
				pending = append(pending, job)
				if len(pending) >= limit {
					break
				}
			}
		}
	}
	return pending, nil
}

func (s *MemoryJobStore) GetScheduled(limit int) ([]*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var scheduled []*Job
	now := time.Now()
	for _, job := range s.jobs {
		if job.CompletedAt == nil && job.FailedAt == nil && job.ScheduledAt.After(now) {
			scheduled = append(scheduled, job)
			if len(scheduled) >= limit {
				break
			}
		}
	}
	return scheduled, nil
}

func (s *MemoryJobStore) MarkCompleted(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		now := time.Now()
		job.CompletedAt = &now
	}
	return nil
}

func (s *MemoryJobStore) MarkFailed(id, errorMsg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		now := time.Now()
		job.FailedAt = &now
		job.Error = errorMsg
	}
	return nil
}

func (s *MemoryJobStore) IncrementAttempts(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		job.Attempts++
		now := time.Now()
		job.StartedAt = &now
	}
	return nil
}

// NewJobQueue creates a new job queue.
func NewJobQueue(store JobStore, workers int) *JobQueue {
	ctx, cancel := context.WithCancel(context.Background())
	return &JobQueue{
		handlers:     make(map[string]JobHandler),
		queue:        make(chan *Job, 1000),
		scheduled:    make(chan *Job, 1000),
		workers:      workers,
		ctx:          ctx,
		cancel:       cancel,
		store:        store,
		pollInterval: 5 * time.Second,
	}
}

// RegisterHandler registers a job handler for a job type.
func (q *JobQueue) RegisterHandler(jobType string, handler JobHandler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[jobType] = handler
}

// Enqueue adds a job to the queue for immediate processing.
func (q *JobQueue) Enqueue(jobType string, payload any, options ...JobOption) (*Job, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	job := &Job{
		ID:            generateJobID(),
		Type:          jobType,
		Payload:       data,
		Priority:      0,
		Attempts:      0,
		MaxAttempts:   3,
		CreatedAt:     time.Now(),
		ScheduledAt:   time.Now(),
	}

	for _, opt := range options {
		opt(job)
	}

	if err := q.store.Save(job); err != nil {
		return nil, err
	}

	select {
	case q.queue <- job:
	case <-q.ctx.Done():
		return nil, q.ctx.Err()
	}

	return job, nil
}

// Schedule adds a job to be processed at a specific time.
func (q *JobQueue) Schedule(jobType string, payload any, runAt time.Time, options ...JobOption) (*Job, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	job := &Job{
		ID:            generateJobID(),
		Type:          jobType,
		Payload:       data,
		Priority:      0,
		Attempts:      0,
		MaxAttempts:   3,
		CreatedAt:     time.Now(),
		ScheduledAt:   runAt,
	}

	for _, opt := range options {
		opt(job)
	}

	if err := q.store.Save(job); err != nil {
		return nil, err
	}

	select {
	case q.scheduled <- job:
	case <-q.ctx.Done():
		return nil, q.ctx.Err()
	}

	return job, nil
}

// JobOption configures a job.
type JobOption func(*Job)

// WithPriority sets the job priority (higher = more important).
func WithPriority(priority int) JobOption {
	return func(j *Job) {
		j.Priority = priority
	}
}

// WithMaxAttempts sets the maximum retry attempts.
func WithMaxAttempts(attempts int) JobOption {
	return func(j *Job) {
		j.MaxAttempts = attempts
	}
}

// Start begins processing jobs.
func (q *JobQueue) Start() {
	for i := 0; i < q.workers; i++ {
		q.workerWg.Add(1)
		go q.worker(i)
	}

	// Scheduled job poller
	q.workerWg.Add(1)
	go q.scheduledPoller()
}

// Stop gracefully stops the job queue.
func (q *JobQueue) Stop() {
	q.cancel()
	q.workerWg.Wait()
}

func (q *JobQueue) worker(id int) {
	defer q.workerWg.Done()

	for {
		select {
		case job := <-q.queue:
			q.processJob(job)
		case <-q.ctx.Done():
			return
		}
	}
}

func (q *JobQueue) scheduledPoller() {
	defer q.workerWg.Done()

	ticker := time.NewTicker(q.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case job := <-q.scheduled:
			// Re-queue when scheduled time arrives
			delay := time.Until(job.ScheduledAt)
			if delay <= 0 {
				select {
				case q.queue <- job:
				case <-q.ctx.Done():
					return
				}
			} else {
				time.AfterFunc(delay, func() {
					select {
					case q.queue <- job:
					case <-q.ctx.Done():
					}
				})
			}
		case <-ticker.C:
			// Poll for scheduled jobs from store
			jobs, err := q.store.GetScheduled(100)
			if err == nil {
				now := time.Now()
				for _, job := range jobs {
					if job.ScheduledAt.Before(now) {
						select {
						case q.queue <- job:
						case <-q.ctx.Done():
							return
						}
					}
				}
			}
		case <-q.ctx.Done():
			return
		}
	}
}

func (q *JobQueue) processJob(job *Job) {
	q.mu.RLock()
	handler, ok := q.handlers[job.Type]
	q.mu.RUnlock()

	if !ok {
		q.store.MarkFailed(job.ID, "no handler registered for job type: "+job.Type)
		return
	}

	// Update attempts
	q.store.IncrementAttempts(job.ID)

	ctx, cancel := context.WithTimeout(q.ctx, 5*time.Minute)
	defer cancel()

	err := handler(ctx, job)
	if err != nil {
		if job.Attempts >= job.MaxAttempts {
			q.store.MarkFailed(job.ID, err.Error())
		} else {
			// Re-queue for retry with exponential backoff
			backoff := time.Duration(job.Attempts*job.Attempts) * time.Second
			job.ScheduledAt = time.Now().Add(backoff)
			q.store.Save(job)
			select {
			case q.queue <- job:
			case <-q.ctx.Done():
			}
		}
		return
	}

	q.store.MarkCompleted(job.ID)
}

// GetJob retrieves a job by ID.
func (q *JobQueue) GetJob(id string) (*Job, error) {
	return q.store.Get(id)
}

// DefaultJobQueue is the global job queue instance.
var DefaultJobQueue *JobQueue

// InitDefaultJobQueue initializes the default job queue.
func InitDefaultJobQueue(store JobStore, workers int) {
	DefaultJobQueue = NewJobQueue(store, workers)
}

// EnqueueJob is a convenience function for the default queue.
func EnqueueJob(jobType string, payload any, options ...JobOption) (*Job, error) {
	if DefaultJobQueue == nil {
		return nil, errors.New("default job queue not initialized")
	}
	return DefaultJobQueue.Enqueue(jobType, payload, options...)
}

// ScheduleJob is a convenience function for the default queue.
func ScheduleJob(jobType string, payload any, runAt time.Time, options ...JobOption) (*Job, error) {
	if DefaultJobQueue == nil {
		return nil, errors.New("default job queue not initialized")
	}
	return DefaultJobQueue.Schedule(jobType, payload, runAt, options...)
}

func generateJobID() string {
	return randomString(16)
}

func randomString(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = chars[time.Now().UnixNano()%int64(len(chars))]
	}
	return string(b)
}

// Scheduler manages recurring jobs.
type Scheduler struct {
	mu         sync.RWMutex
	jobs       map[string]*ScheduledJob
	ctx        context.Context
	cancel     context.CancelFunc
	jobQueue   *JobQueue
	checkEvery time.Duration
}

// ScheduledJob represents a recurring job.
type ScheduledJob struct {
	Name     string
	Spec     string
	JobType  string
	Payload  any
	Options  []JobOption
	NextRun  time.Time
	PrevRun  *time.Time
	Running  bool
}

// NewScheduler creates a new scheduler.
func NewScheduler(jobQueue *JobQueue) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		jobs:       make(map[string]*ScheduledJob),
		ctx:        ctx,
		cancel:     cancel,
		jobQueue:   jobQueue,
		checkEvery: time.Minute,
	}
}

// WithCheckInterval sets the scheduler check interval (for testing).
func (s *Scheduler) WithCheckInterval(d time.Duration) *Scheduler {
	s.checkEvery = d
	return s
}

// AddJob adds a recurring job with a cron-like spec.
func (s *Scheduler) AddJob(name, spec, jobType string, payload any, options ...JobOption) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[name]; exists {
		return errors.New("job already exists: " + name)
	}

	job := &ScheduledJob{
		Name:    name,
		Spec:    spec,
		JobType: jobType,
		Payload: payload,
		Options: options,
		NextRun: s.nextRunTime(spec),
	}
	s.jobs[name] = job
	return nil
}

// RemoveJob removes a scheduled job.
func (s *Scheduler) RemoveJob(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[name]; !exists {
		return errors.New("job not found: " + name)
	}
	delete(s.jobs, name)
	return nil
}

// Start begins the scheduler.
func (s *Scheduler) Start() {
	go s.run()
}

// Stop stops the scheduler.
func (s *Scheduler) Stop() {
	s.cancel()
}

func (s *Scheduler) run() {
	// Check immediately on start
	s.checkJobs()

	ticker := time.NewTicker(s.checkEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.checkJobs()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Scheduler) checkJobs() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for _, job := range s.jobs {
		if !job.Running && now.After(job.NextRun) {
			job.Running = true
			job.PrevRun = &now
			job.NextRun = s.nextRunTime(job.Spec)

			go func(j *ScheduledJob) {
				s.jobQueue.Enqueue(j.JobType, j.Payload, j.Options...)
				s.mu.Lock()
				j.Running = false
				s.mu.Unlock()
			}(job)
		}
	}
}

func (s *Scheduler) nextRunTime(spec string) time.Time {
	// Simple cron parser for common patterns
	// Supports: @every <duration>, @hourly, @daily, @weekly, @monthly
	now := time.Now()

	switch spec {
	case "@hourly":
		return time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+1, 0, 0, 0, now.Location())
	case "@daily":
		return time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	case "@weekly":
		return time.Date(now.Year(), now.Month(), now.Day()+(7-int(now.Weekday())), 0, 0, 0, 0, now.Location())
	case "@monthly":
		return time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
	default:
		// Parse @every <duration>
		if len(spec) > 7 && spec[:7] == "@every " {
			duration, err := time.ParseDuration(spec[7:])
			if err == nil {
				return now.Add(duration)
			}
		}
		return now.Add(time.Hour) // Default fallback
	}
}

// DefaultScheduler is the global scheduler instance.
var DefaultScheduler *Scheduler

// InitDefaultScheduler initializes the default scheduler.
func InitDefaultScheduler(jobQueue *JobQueue) {
	DefaultScheduler = NewScheduler(jobQueue)
}

// AddScheduledJob is a convenience function for the default scheduler.
func AddScheduledJob(name, spec, jobType string, payload any, options ...JobOption) error {
	if DefaultScheduler == nil {
		return errors.New("default scheduler not initialized")
	}
	return DefaultScheduler.AddJob(name, spec, jobType, payload, options...)
}

// RemoveScheduledJob is a convenience function for the default scheduler.
func RemoveScheduledJob(name string) error {
	if DefaultScheduler == nil {
		return errors.New("default scheduler not initialized")
	}
	return DefaultScheduler.RemoveJob(name)
}