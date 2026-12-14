package main

import (
	"fmt"
	"io"
	"sort"
	"time"
)

const transactionTopic = "kura.transaction.v1"

type report struct {
	postings        int
	holds           int
	confirmed       confirmed
	burstDuration   time.Duration
	kills           []kill
	outboxRows      int
	outboxRetried   int
	records         int
	distinctEvents  int
	duplicates      int
	redeliveredKeys int
	keys            int
	unpublished     int
	lost            int
	multiVersionKey int
	perTopic        map[string]int
	violations      []string
}

func (r *report) addViolation(format string, args ...any) {
	r.violations = append(r.violations, fmt.Sprintf(format, args...))
}

func (r *report) verify(rows []outboxRow, records []topicRecord, burst confirmed, tenantID string) {
	r.outboxRows = len(rows)
	r.records = len(records)
	r.perTopic = map[string]int{}
	r.verifyKills()

	byID := make(map[string]outboxRow, len(rows))
	aggregates := map[string]int{}
	for _, row := range rows {
		byID[row.id] = row
		aggregates[row.aggregateID]++
		if !row.published {
			r.unpublished++
			r.addViolation("outbox %s (%s %s v%d) has no published_at", row.id, row.topic, row.aggregateID, row.aggregateVersion)
		}
		if row.attempts > 0 {
			r.outboxRetried++
		}
	}

	deliveries := map[string]int{}
	for _, rec := range records {
		r.perTopic[rec.topic]++
		deliveries[rec.eventID]++
		row, ok := byID[rec.eventID]
		switch {
		case !ok:
			r.addViolation("record %s/%d@%d ce_id=%q has no outbox row", rec.topic, rec.partition, rec.offset, rec.eventID)
		case rec.topic != row.topic || rec.aggregateVersion != row.aggregateVersion || rec.key != tenantID+":"+row.aggregateID || rec.tenantID != tenantID:
			r.addViolation("record %s/%d@%d ce_id=%s does not match its outbox row (key=%q v%d)", rec.topic, rec.partition, rec.offset, rec.eventID, rec.key, rec.aggregateVersion)
		}
	}
	r.distinctEvents = len(deliveries)
	for _, row := range rows {
		switch n := deliveries[row.id]; {
		case n == 0:
			r.lost++
			r.addViolation("outbox %s (%s %s v%d) never reached the topic", row.id, row.topic, row.aggregateID, row.aggregateVersion)
		case n > 1:
			r.duplicates += n - 1
		}
	}

	r.verifyOrder(records)

	for _, id := range burst.transactionIDs {
		if aggregates[id] == 0 {
			r.addViolation("confirmed transaction %s has no outbox row", id)
		}
	}
	for _, id := range burst.holdIDs {
		if aggregates[id] < 2 {
			r.addViolation("cancelled hold %s has %d outbox rows, want 2", id, aggregates[id])
		}
	}
	if len(burst.transactionIDs) != r.postings {
		r.addViolation("confirmed postings = %d, want %d", len(burst.transactionIDs), r.postings)
	}
	if r.perTopic[transactionTopic] < len(burst.transactionIDs) {
		r.addViolation("%s has %d records for %d confirmed postings", transactionTopic, r.perTopic[transactionTopic], len(burst.transactionIDs))
	}
}

// verifyOrder checks the order a consumer that dedupes by ce-id sees: a redelivered event may repeat an older version, a first delivery may not.
func (r *report) verifyOrder(records []topicRecord) {
	type keyState struct {
		partition   int32
		lastVersion int64
		redelivered bool
		versions    map[int64]bool
	}
	keys := map[string]*keyState{}
	seen := map[string]bool{}
	for _, rec := range records {
		k, ok := keys[rec.key]
		if !ok {
			k = &keyState{partition: rec.partition, lastVersion: -1, versions: map[int64]bool{}}
			keys[rec.key] = k
		}
		if k.partition != rec.partition {
			r.addViolation("key %s found on partitions %d and %d", rec.key, k.partition, rec.partition)
		}
		k.versions[rec.aggregateVersion] = true
		if seen[rec.eventID] {
			k.redelivered = true
			continue
		}
		seen[rec.eventID] = true
		if rec.aggregateVersion < k.lastVersion {
			r.addViolation("key %s: v%d first delivered after v%d at %s/%d@%d", rec.key, rec.aggregateVersion, k.lastVersion, rec.topic, rec.partition, rec.offset)
		}
		k.lastVersion = max(k.lastVersion, rec.aggregateVersion)
	}
	r.keys = len(keys)
	for _, k := range keys {
		if k.redelivered {
			r.redeliveredKeys++
		}
		if len(k.versions) > 1 {
			r.multiVersionKey++
		}
	}
}

func (r *report) verifyKills() {
	var workerKills int
	for _, k := range r.kills {
		if k.err != nil {
			r.addViolation("kill of %s at %d: %v", k.service, k.atProgress, k.err)
			continue
		}
		if k.service == serviceOutboxWorker {
			workerKills++
		}
	}
	if workerKills == 0 {
		r.addViolation("the outbox worker was never killed while publishing")
	}
}

func (r *report) print(w io.Writer) {
	_, _ = fmt.Fprintln(w, "== chaos-outbox report")
	_, _ = fmt.Fprintf(w, "burst: %d postings + %d holds (create+cancel) confirmed=%d/%d in %s\n",
		r.postings, r.holds, len(r.confirmed.transactionIDs), len(r.confirmed.holdIDs), r.burstDuration.Round(time.Millisecond))
	for _, k := range r.kills {
		status := "ok"
		if k.err != nil {
			status = k.err.Error()
		}
		_, _ = fmt.Fprintf(w, "kill -9 %-24s at request %5d  outbox published=%4d pending=%4d  %s\n", k.service, k.atProgress, k.publishedAt, k.pendingAtKill, status)
	}
	_, _ = fmt.Fprintf(w, "outbox: rows=%d unpublished=%d rows-with-failed-attempts=%d\n", r.outboxRows, r.unpublished, r.outboxRetried)
	topics := make([]string, 0, len(r.perTopic))
	for t := range r.perTopic {
		topics = append(topics, t)
	}
	sort.Strings(topics)
	for _, t := range topics {
		_, _ = fmt.Fprintf(w, "topic %-22s records=%d\n", t, r.perTopic[t])
	}
	_, _ = fmt.Fprintf(w, "events: records=%d distinct=%d duplicates=%d lost=%d\n", r.records, r.distinctEvents, r.duplicates, r.lost)
	_, _ = fmt.Fprintf(w, "keys: %d (with several versions=%d, with redeliveries=%d)\n", r.keys, r.multiVersionKey, r.redeliveredKeys)
	_, _ = fmt.Fprintf(w, "violations: %d\n", len(r.violations))
	for i, v := range r.violations {
		if i == 20 {
			_, _ = fmt.Fprintf(w, "  ... %d more\n", len(r.violations)-20)
			break
		}
		_, _ = fmt.Fprintln(w, "  -", v)
	}
}
