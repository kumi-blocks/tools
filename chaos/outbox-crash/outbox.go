package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type outboxDB struct {
	pool   *pgxpool.Pool
	tables []string
}

type outboxRow struct {
	id               string
	aggregateType    string
	aggregateID      string
	aggregateVersion int64
	topic            string
	published        bool
	attempts         int
}

func openOutbox(ctx context.Context, s settings) (*outboxDB, error) {
	url := "postgres://kumi:kumi@localhost:" + strconv.Itoa(s.postgresPort) + "/kumi?sslmode=disable"
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	tables, err := findOutboxTables(ctx, pool, s.tenantSchema)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &outboxDB{pool: pool, tables: tables}, nil
}

func findOutboxTables(ctx context.Context, pool *pgxpool.Pool, tenantSchema string) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT table_schema FROM information_schema.tables
		WHERE table_name = 'outbox' AND (table_schema = $1 OR starts_with(table_schema, $1 || '_')) ORDER BY 1`, tenantSchema)
	if err != nil {
		return nil, err
	}
	schemas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(schemas) == 0 {
		return nil, fmt.Errorf("no outbox table under schema %s", tenantSchema)
	}
	tables := make([]string, len(schemas))
	for i, schema := range schemas {
		tables[i] = pgx.Identifier{schema, "outbox"}.Sanitize()
	}
	return tables, nil
}

func (db *outboxDB) buildUnion(columns string) string {
	parts := make([]string, len(db.tables))
	for i, table := range db.tables {
		parts[i] = "SELECT " + columns + " FROM " + table
	}
	return strings.Join(parts, " UNION ALL ")
}

func (db *outboxDB) close() {
	db.pool.Close()
}

func (db *outboxDB) countPending(ctx context.Context) (int, error) {
	var n int
	err := db.pool.QueryRow(ctx, "SELECT count(*) FROM ("+db.buildUnion("published_at")+") o WHERE published_at IS NULL").Scan(&n)
	return n, err
}

func (db *outboxDB) countPublished(ctx context.Context) (int, error) {
	var n int
	err := db.pool.QueryRow(ctx, "SELECT count(*) FROM ("+db.buildUnion("published_at")+") o WHERE published_at IS NOT NULL").Scan(&n)
	return n, err
}

func (db *outboxDB) waitPublishing(ctx context.Context, timeout time.Duration) (int, error) {
	start, err := db.countPublished(ctx)
	if err != nil {
		return 0, err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		now, err := db.countPublished(ctx)
		if err != nil {
			return 0, err
		}
		if now > start {
			return now, nil
		}
	}
	return 0, fmt.Errorf("relay published nothing in %s", timeout)
}

func (db *outboxDB) waitDrained(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		pending, err := db.countPending(ctx)
		if err != nil {
			return fmt.Errorf("count pending outbox: %w", err)
		}
		if pending == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("outbox not drained after %s: pending=%d", timeout, pending)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (db *outboxDB) readOutbox(ctx context.Context) ([]outboxRow, error) {
	rows, err := db.pool.Query(ctx, db.buildUnion("id::text, aggregate_type, aggregate_id, aggregate_version, topic, published_at IS NOT NULL, attempts"))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (outboxRow, error) {
		var r outboxRow
		err := row.Scan(&r.id, &r.aggregateType, &r.aggregateID, &r.aggregateVersion, &r.topic, &r.published, &r.attempts)
		return r, err
	})
}

func listTopics(rows []outboxRow) []string {
	seen := map[string]bool{}
	var topics []string
	for _, r := range rows {
		if !seen[r.topic] {
			seen[r.topic] = true
			topics = append(topics, r.topic)
		}
	}
	return topics
}
