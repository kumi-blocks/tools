package main

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const workerDowntime = 300 * time.Millisecond

type kill struct {
	service       string
	atProgress    int
	pendingAtKill int
	publishedAt   int
	err           error
}

type chaos struct {
	st        *stack
	db        *outboxDB
	logger    *slog.Logger
	triggers  chan int
	wg        sync.WaitGroup
	mu        sync.Mutex
	plan      []plannedKill
	kills     []kill
	closeOnce sync.Once
}

type plannedKill struct {
	threshold int
	service   string
	fired     bool
}

func newChaos(st *stack, db *outboxDB, s settings, logger *slog.Logger) *chaos {
	total := s.postings + s.holds
	c := &chaos{st: st, db: db, logger: logger}
	for i := 1; i <= s.workerKills; i++ {
		c.plan = append(c.plan, plannedKill{threshold: total * i / (s.workerKills + 2), service: serviceOutboxWorker})
	}
	if s.killRedpanda {
		c.plan = append(c.plan, plannedKill{threshold: total * (s.workerKills + 1) / (s.workerKills + 2), service: serviceRedpanda})
	}
	c.triggers = make(chan int, len(c.plan))
	c.wg.Go(c.runKills)
	return c
}

func (c *chaos) observeProgress(done, _ int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.plan {
		if !c.plan[i].fired && done >= c.plan[i].threshold {
			c.plan[i].fired = true
			c.triggers <- i
		}
	}
}

func (c *chaos) runKills() {
	for i := range c.triggers {
		c.mu.Lock()
		p := c.plan[i]
		c.mu.Unlock()
		k := c.killAndRestart(p)
		c.mu.Lock()
		c.kills = append(c.kills, k)
		c.mu.Unlock()
	}
}

func (c *chaos) killAndRestart(p plannedKill) kill {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	k := kill{service: p.service, atProgress: p.threshold}
	if k.err = c.ensureRunning(ctx, p.service); k.err != nil {
		return k
	}
	if p.service == serviceOutboxWorker {
		if k.publishedAt, k.err = c.db.waitPublishing(ctx, 30*time.Second); k.err != nil {
			return k
		}
	}
	if k.pendingAtKill, k.err = c.db.countPending(ctx); k.err != nil {
		return k
	}
	if k.err = c.st.killService(ctx, p.service); k.err != nil {
		c.logger.Error("kill failed", "service", p.service, "error", k.err)
		return k
	}
	c.logger.Info("killed", "service", p.service, "at_progress", p.threshold, "pending_outbox", k.pendingAtKill, "published_outbox", k.publishedAt)
	time.Sleep(workerDowntime)
	if p.service == serviceRedpanda {
		time.Sleep(2 * time.Second)
	}
	if k.err = c.st.startService(ctx, p.service); k.err != nil {
		c.logger.Error("restart failed", "service", p.service, "error", k.err)
		return k
	}
	if p.service == serviceRedpanda {
		k.err = c.st.waitHealthy(ctx, serviceRedpanda, time.Minute)
	}
	c.logger.Info("restarted", "service", p.service)
	return k
}

func (c *chaos) ensureRunning(ctx context.Context, service string) error {
	running, err := c.st.checkRunning(ctx, service)
	if err != nil || running {
		return err
	}
	c.logger.Warn("service was down before its kill, starting it", "service", service)
	if err := c.st.startService(ctx, service); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return nil
}

func (c *chaos) finish() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		for i := range c.plan {
			if !c.plan[i].fired {
				c.plan[i].fired = true
				c.triggers <- i
			}
		}
		c.mu.Unlock()
		close(c.triggers)
	})
	c.wg.Wait()
}
