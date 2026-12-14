package main

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	asset           = "BRL"
	requestAttempts = 5
)

type ledgerAPI struct {
	baseURL       string
	authorization string
	client        *http.Client
}

type fixture struct {
	ledgerID    string
	source      string
	destination string
	payer       string
}

type confirmed struct {
	transactionIDs []string
	holdIDs        []string
}

type resource struct {
	ID string `json:"id"`
}

func newLedgerAPI(s settings, token string) *ledgerAPI {
	return &ledgerAPI{
		baseURL:       "https://localhost:" + strconv.Itoa(s.edgePort) + "/ledger",
		authorization: "Bearer " + token,
		client: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
			MaxIdleConnsPerHost: 256,
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		}},
	}
}

func newKey() string {
	return cryptorand.Text()
}

func (a *ledgerAPI) post(ctx context.Context, path, key string, body any, dst any) error {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return err
		}
	}
	var lastErr error
	for attempt := range requestAttempts {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
		}
		status, respBody, err := a.send(ctx, path, key, raw)
		switch {
		case err != nil:
			lastErr = err
		case status >= http.StatusInternalServerError || status == http.StatusConflict || status == http.StatusTooManyRequests:
			lastErr = fmt.Errorf("POST %s: %d %s", path, status, respBody)
		case status != http.StatusCreated && status != http.StatusOK:
			return fmt.Errorf("POST %s: %d %s", path, status, respBody)
		default:
			if dst == nil {
				return nil
			}
			return json.Unmarshal(respBody, dst)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return lastErr
}

func (a *ledgerAPI) send(ctx context.Context, path, key string, raw []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", a.authorization)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

func (a *ledgerAPI) createFixture(ctx context.Context) (fixture, error) {
	var ledger, source, destination, payer resource
	if err := a.post(ctx, "/v1/ledgers", "", map[string]any{"name": "chaos-" + newKey()}, &ledger); err != nil {
		return fixture{}, err
	}
	if err := a.post(ctx, "/v1/assets", "", map[string]any{"code": asset, "name": asset, "scale": 2}, nil); err != nil {
		return fixture{}, err
	}
	accounts := []struct {
		alias, name string
		overdraft   bool
		dst         *resource
	}{
		{"chaos-source", "Source", true, &source},
		{"chaos-destination", "Destination", false, &destination},
		{"chaos-payer", "Payer", false, &payer},
	}
	for _, acc := range accounts {
		body := map[string]any{"ledger_id": ledger.ID, "alias": acc.alias, "name": acc.name, "allow_overdraft": acc.overdraft}
		if err := a.post(ctx, "/v1/accounts", "", body, acc.dst); err != nil {
			return fixture{}, err
		}
	}
	f := fixture{ledgerID: ledger.ID, source: source.ID, destination: destination.ID, payer: payer.ID}
	if _, err := a.createTransfer(ctx, f, f.source, f.payer, "100000000"); err != nil {
		return fixture{}, fmt.Errorf("fund payer: %w", err)
	}
	return f, nil
}

func (a *ledgerAPI) createTransfer(ctx context.Context, f fixture, from, to, amount string) (string, error) {
	var tx resource
	body := map[string]any{
		"ledger_id":   f.ledgerID,
		"description": "chaos transfer",
		"legs": []map[string]any{
			{"account_id": from, "direction": "debit", "amount": amount, "asset": asset},
			{"account_id": to, "direction": "credit", "amount": amount, "asset": asset},
		},
	}
	err := a.post(ctx, "/v1/transactions", newKey(), body, &tx)
	return tx.ID, err
}

func (a *ledgerAPI) createAndCancelHold(ctx context.Context, f fixture) (string, error) {
	var hold resource
	body := map[string]any{"ledger_id": f.ledgerID, "account_id": f.payer, "amount": "1", "asset": asset}
	if err := a.post(ctx, "/v1/holds", newKey(), body, &hold); err != nil {
		return "", err
	}
	return hold.ID, a.post(ctx, "/v1/holds/"+hold.ID+"/cancel", newKey(), nil, nil)
}

func (a *ledgerAPI) fireBurst(ctx context.Context, f fixture, s settings, onProgress func(done, total int)) (confirmed, error) {
	total := s.postings + s.holds
	kinds := make([]bool, total)
	for i := range s.postings {
		kinds[i] = true
	}
	rand.Shuffle(total, func(i, j int) { kinds[i], kinds[j] = kinds[j], kinds[i] })
	jobs := make(chan bool)
	var (
		mu       sync.Mutex
		result   confirmed
		firstErr error
		done     atomic.Int64
		wg       sync.WaitGroup
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for range s.concurrency {
		wg.Go(func() {
			for posting := range jobs {
				id, err := a.runJob(ctx, f, posting)
				mu.Lock()
				switch {
				case err != nil && firstErr == nil:
					firstErr = err
					cancel()
				case err == nil && posting:
					result.transactionIDs = append(result.transactionIDs, id)
				case err == nil:
					result.holdIDs = append(result.holdIDs, id)
				}
				mu.Unlock()
				onProgress(int(done.Add(1)), total)
			}
		})
	}
	pace := time.NewTicker(max(s.burstDuration/time.Duration(total), time.Microsecond))
	defer pace.Stop()
	for _, posting := range kinds {
		if !waitTick(ctx, pace.C) {
			break
		}
		jobs <- posting
	}
	close(jobs)
	wg.Wait()
	return result, firstErr
}

func waitTick(ctx context.Context, tick <-chan time.Time) bool {
	select {
	case <-ctx.Done():
		return false
	case <-tick:
		return true
	}
}

func (a *ledgerAPI) runJob(ctx context.Context, f fixture, posting bool) (string, error) {
	if posting {
		return a.createTransfer(ctx, f, f.source, f.destination, "1")
	}
	return a.createAndCancelHold(ctx, f)
}
