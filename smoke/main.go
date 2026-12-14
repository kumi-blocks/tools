package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kumi-labs/kumi-core/go/ids"
	"github.com/kumi-labs/kumi-runtime/go/telemetry"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel"
)

type settings struct {
	databaseURL  string
	kafkaBrokers string
	topic        string
	grafanaURL   string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smoke failed:", err)
		os.Exit(1)
	}
}

func readEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	s := settings{
		databaseURL:  readEnv("DATABASE_URL", "postgres://kumi:kumi@localhost:5432/kumi?sslmode=disable"),
		kafkaBrokers: readEnv("KAFKA_BROKERS", "localhost:19092"),
		topic:        readEnv("SMOKE_TOPIC", "kumi.smoke"),
		grafanaURL:   readEnv("GRAFANA_URL", "http://localhost:3000"),
	}
	ctx := context.Background()
	shutdown, err := telemetry.Setup(ctx, telemetry.Settings{ServiceName: "kumi-smoke", ServiceVersion: "dev", Environment: "local", RunMode: "all"})
	if err != nil {
		return err
	}
	logger := telemetry.NewLogger(os.Stdout, "kumi-smoke", slog.LevelInfo, nil)

	ctx, span := otel.Tracer("github.com/kumi-labs/kumi-tools/smoke").Start(ctx, "smoke.run")
	traceID := span.SpanContext().TraceID().String()
	eventID := ids.NewV7()
	runErr := errors.Join(writePostgres(ctx, s, eventID), publishRedpanda(ctx, s, eventID))
	logger.InfoContext(ctx, "smoke finished", "event_id", eventID.String(), "error", runErr)
	span.End()
	if err := shutdown(context.Background()); err != nil {
		return err
	}
	if runErr != nil {
		return runErr
	}
	fmt.Printf("event_id=%s trace_id=%s\n", eventID, traceID)
	return waitTraceInGrafana(s.grafanaURL, traceID)
}

func writePostgres(ctx context.Context, s settings, eventID ids.UUID) error {
	cfg, err := pgxpool.ParseConfig(s.databaseURL)
	if err != nil {
		return err
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS smoke_events (id uuid PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("postgres create: %w", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO smoke_events (id) VALUES ($1)`, eventID.String()); err != nil {
		return fmt.Errorf("postgres insert: %w", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM smoke_events WHERE id = $1`, eventID.String()).Scan(&count); err != nil || count != 1 {
		return fmt.Errorf("postgres verify: count=%d err=%v", count, err)
	}
	fmt.Println("postgres: row written", eventID)
	return nil
}

func publishRedpanda(ctx context.Context, s settings, eventID ids.UUID) error {
	tracing := kotel.NewKotel(kotel.WithTracer(kotel.NewTracer()))
	client, err := kgo.NewClient(
		kgo.SeedBrokers(s.kafkaBrokers),
		kgo.AllowAutoTopicCreation(),
		kgo.WithHooks(tracing.Hooks()...),
	)
	if err != nil {
		return err
	}
	defer client.Close()
	payload, _ := json.Marshal(map[string]string{"id": eventID.String(), "type": "kumi.smoke.v1"})
	record := &kgo.Record{Topic: s.topic, Key: []byte(eventID.String()), Value: payload}
	if err := client.ProduceSync(ctx, record).FirstErr(); err != nil {
		return fmt.Errorf("redpanda produce: %w", err)
	}
	fmt.Printf("redpanda: published to %s partition=%d offset=%d\n", s.topic, record.Partition, record.Offset)
	return nil
}

func waitTraceInGrafana(grafanaURL, traceID string) error {
	url := grafanaURL + "/api/datasources/proxy/uid/tempo/api/v2/traces/" + traceID
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && bytes.Contains(body, []byte(`"smoke.run"`)) && bytes.Contains(body, []byte(`"INSERT"`)) && bytes.Contains(body, []byte(`publish`)) {
				fmt.Printf("grafana: trace %s found via Grafana Tempo datasource with postgres and redpanda spans (%d bytes)\n", traceID, len(body))
				return nil
			}
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("trace %s not found in Grafana/Tempo within 60s", traceID)
}
