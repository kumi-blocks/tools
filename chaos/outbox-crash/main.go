package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type settings struct {
	root          string
	project       string
	postings      int
	holds         int
	concurrency   int
	workerKills   int
	killRedpanda  bool
	tenantID      string
	tenantSchema  string
	postgresPort  int
	kafkaPort     int
	edgePort      int
	drainTimeout  time.Duration
	burstDuration time.Duration
	keepStackOnUp bool
}

func main() {
	s := readSettings()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := run(ctx, s, logger)
	if r != nil {
		r.print(os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "chaos-outbox failed:", err)
		os.Exit(1)
	}
	fmt.Println("chaos-outbox: OK")
}

func readSettings() settings {
	var s settings
	flag.StringVar(&s.root, "root", "../../..", "repository root")
	flag.StringVar(&s.project, "project", "kumi-chaos", "compose project name")
	flag.IntVar(&s.postings, "postings", 2000, "postings fired in the burst")
	flag.IntVar(&s.holds, "holds", 200, "holds created and cancelled in the burst, two versions per key")
	flag.IntVar(&s.concurrency, "concurrency", 32, "concurrent HTTP requests")
	flag.IntVar(&s.workerKills, "worker-kills", 5, "SIGKILLs sent to the outbox worker during the burst")
	flag.BoolVar(&s.killRedpanda, "kill-redpanda", true, "SIGKILL Redpanda once during the burst")
	flag.StringVar(&s.tenantID, "tenant", "01990000-0000-7000-8000-00000000000a", "tenant id")
	flag.StringVar(&s.tenantSchema, "schema", "tenant_acme", "tenant schema")
	flag.IntVar(&s.postgresPort, "postgres-port", 25432, "host port for Postgres")
	flag.IntVar(&s.kafkaPort, "kafka-port", 29092, "host port for Redpanda")
	flag.IntVar(&s.edgePort, "edge-port", 28443, "host port for the edge (Envoy, TLS with the dev certificate)")
	flag.DurationVar(&s.burstDuration, "burst-duration", 30*time.Second, "time the burst is spread over")
	flag.DurationVar(&s.drainTimeout, "drain-timeout", 3*time.Minute, "time allowed for the outbox to drain")
	flag.BoolVar(&s.keepStackOnUp, "keep", false, "keep the chaos stack after the run")
	flag.Parse()
	if abs, err := filepath.Abs(s.root); err == nil {
		s.root = abs
	}
	return s
}

func run(ctx context.Context, s settings, logger *slog.Logger) (*report, error) {
	st := newStack(s, logger)
	if !s.keepStackOnUp {
		defer st.tearDown()
	}
	if err := st.bringUp(ctx); err != nil {
		return nil, err
	}
	db, err := openOutbox(ctx, s)
	if err != nil {
		return nil, err
	}
	defer db.close()

	token, err := st.mintToken(ctx)
	if err != nil {
		return nil, err
	}
	api := newLedgerAPI(s, token)
	fixture, err := api.createFixture(ctx)
	if err != nil {
		return nil, fmt.Errorf("create fixture: %w", err)
	}
	logger.Info("fixture created", "ledger_id", fixture.ledgerID, "source", fixture.source, "destination", fixture.destination)

	r := &report{postings: s.postings, holds: s.holds}
	chaos := newChaos(st, db, s, logger)
	started := time.Now()
	burst, burstErr := api.fireBurst(ctx, fixture, s, chaos.observeProgress)
	r.burstDuration = time.Since(started)
	chaos.finish()
	r.kills = chaos.kills
	r.confirmed = burst
	if burstErr != nil {
		return r, fmt.Errorf("burst: %w", burstErr)
	}
	if err := st.startService(ctx, serviceOutboxWorker); err != nil {
		return r, err
	}

	if err := db.waitDrained(ctx, s.drainTimeout); err != nil {
		return r, err
	}
	rows, err := db.readOutbox(ctx)
	if err != nil {
		return r, err
	}
	records, err := readTopics(ctx, s, listTopics(rows))
	if err != nil {
		return r, err
	}
	r.verify(rows, records, burst, s.tenantID)
	if len(r.violations) > 0 {
		return r, errors.New("invariants violated")
	}
	return r, nil
}
