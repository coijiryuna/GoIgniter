package config

import (
	"fmt"
	"strings"

	"goigniter/system"
)

type QueueConfig struct {
	Enabled    bool
	Workers    int
	Store      string
	Redis      RedisConfig
	Scheduler  SchedulerConfig
}

type SchedulerConfig struct {
	Enabled bool
}

func loadQueueConfig(sessionRedis RedisConfig) (QueueConfig, error) {
	enabled, err := envBool("queue.enabled", false)
	if err != nil {
		return QueueConfig{}, err
	}

	if !enabled {
		return QueueConfig{Enabled: false}, nil
	}

	workers, err := envInt("queue.workers", 4)
	if err != nil {
		return QueueConfig{}, err
	}
	if workers < 1 {
		workers = 1
	}

	driver := strings.ToLower(strings.TrimSpace(envValue("queue.driver", "memory")))
	if driver != "memory" && driver != "redis" {
		return QueueConfig{}, fmt.Errorf("configuration queue.driver must be Memory or Redis")
	}

	database, err := envNonNegativeInt("queue.redis_db", sessionRedis.Database, "session.redis_db")
	if err != nil {
		return QueueConfig{}, err
	}

	schedulerEnabled, err := envBool("queue.scheduler_enabled", false)
	if err != nil {
		return QueueConfig{}, err
	}

	return QueueConfig{
		Enabled: true,
		Workers: workers,
		Store:   driver,
		Redis: RedisConfig{
			Address:  envValue("queue.redis_addr", sessionRedis.Address),
			Password: envValue("queue.redis_password", sessionRedis.Password),
			Database: database,
			Prefix:   envValue("queue.redis_prefix", "goigniter:queue:"),
		},
		Scheduler: SchedulerConfig{
			Enabled: schedulerEnabled,
		},
	}, nil
}

func (c QueueConfig) NewJobStore() (system.JobStore, error) {
	if !c.Enabled {
		return nil, nil
	}

	switch c.Store {
	case "memory", "":
		return system.NewMemoryJobStore(), nil
	case "redis":
		return nil, fmt.Errorf("Redis job store not yet implemented")
	default:
		return nil, fmt.Errorf("unsupported queue driver %q", c.Store)
	}
}

func (c QueueConfig) NewJobQueue() (*system.JobQueue, error) {
	if !c.Enabled {
		return nil, nil
	}

	store, err := c.NewJobStore()
	if err != nil {
		return nil, err
	}
	return system.NewJobQueue(store, c.Workers), nil
}

func (c QueueConfig) NewScheduler(jobQueue *system.JobQueue) *system.Scheduler {
	if !c.Enabled || !c.Scheduler.Enabled {
		return nil
	}
	return system.NewScheduler(jobQueue)
}