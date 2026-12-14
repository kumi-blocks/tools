package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

const (
	hashiraRefreshEvery = 5 * time.Second
	hashiraLookupWait   = 3 * time.Second
	hashiraTenantsScope = "hashira:tenants:read"
	hashiraAudience     = "hashira"
	hashiraPageLimit    = "200"
)

// hashiraTenants keeps the tenants registered in Hashira, so tenants it creates get a kid in the JWKS
// and tokens from the token endpoint. Enabled only by DEV_ISSUER_HASHIRA_URL.
//
// Hashira verifies the lookup with this issuer's JWKS, so the JWKS never waits on Hashira: it serves the
// last list, refreshed in the background (refreshLoop) and outside any lock.
type hashiraTenants struct {
	baseURL string
	client  *http.Client
	key     signingKey
	s       settings
	logger  *slog.Logger

	mu      sync.RWMutex
	tenants []string
}

func newHashiraTenants(baseURL string, s settings, key signingKey, logger *slog.Logger) *hashiraTenants {
	return &hashiraTenants{baseURL: baseURL, client: &http.Client{Timeout: 5 * time.Second}, key: key, s: s, logger: logger}
}

func (h *hashiraTenants) listTenants() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.tenants
}

// refreshTenants replaces the list on success and keeps the last one on failure.
func (h *hashiraTenants) refreshTenants(ctx context.Context) error {
	tenants, err := h.fetchTenants(ctx)
	if err != nil {
		h.logger.WarnContext(ctx, "hashira tenants lookup failed", "serving_cached", len(h.listTenants()), "error", err)
		return err
	}
	h.mu.Lock()
	h.tenants = tenants
	h.mu.Unlock()
	return nil
}

func (h *hashiraTenants) refreshLoop(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		_ = h.refreshTenants(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h *hashiraTenants) fetchTenants(ctx context.Context) ([]string, error) {
	token, err := h.mintPlatformToken()
	if err != nil {
		return nil, err
	}
	var tenants []string
	cursor := ""
	for {
		query := url.Values{"limit": {hashiraPageLimit}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		page, err := h.fetchPage(ctx, token, query)
		if err != nil {
			return nil, err
		}
		for _, t := range page.Data {
			tenants = append(tenants, t.ID)
		}
		if !page.Page.HasMore || page.Page.NextCursor == "" {
			return tenants, nil
		}
		cursor = page.Page.NextCursor
	}
}

type tenantPage struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
	Page struct {
		HasMore    bool   `json:"has_more"`
		NextCursor string `json:"next_cursor"`
	} `json:"page"`
}

func (h *hashiraTenants) fetchPage(ctx context.Context, token string, query url.Values) (tenantPage, error) {
	var page tenantPage
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.baseURL+"/v1/tenants?"+query.Encode(), nil)
	if err != nil {
		return page, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := h.client.Do(req)
	if err != nil {
		return page, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return page, fmt.Errorf("GET /v1/tenants: status %d", resp.StatusCode)
	}
	return page, json.NewDecoder(resp.Body).Decode(&page)
}

func (h *hashiraTenants) mintPlatformToken() (string, error) {
	s := h.s
	s.audience = hashiraAudience
	req := mintRequest{tenantID: s.platformTenant, scopes: []string{hashiraTenantsScope}, subject: "dev-issuer", clientID: "dev-issuer", ttl: time.Minute}
	return h.key.signToken(s, req, time.Now())
}

// listKnownTenants is the configured tenants plus, when enabled, the last list read from Hashira. It never calls Hashira.
func (s settings) listKnownTenants() []string {
	if s.hashira == nil {
		return s.tenants
	}
	tenants := slices.Clone(s.tenants)
	for _, tid := range s.hashira.listTenants() {
		if !slices.Contains(tenants, tid) {
			tenants = append(tenants, tid)
		}
	}
	return tenants
}

// isKnownTenant checks the known tenants and, for a tenant Hashira may have just created, refreshes once.
// Only the token endpoint calls it; Hashira never waits on that endpoint.
func (s settings) isKnownTenant(ctx context.Context, tenantID string) bool {
	if slices.Contains(s.listKnownTenants(), tenantID) {
		return true
	}
	if s.hashira == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, hashiraLookupWait)
	defer cancel()
	if err := s.hashira.refreshTenants(ctx); err != nil {
		return false
	}
	return slices.Contains(s.listKnownTenants(), tenantID)
}
