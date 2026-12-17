package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/caarlos0/env/v11"
	"github.com/kumi-blocks/libs/kumi-auth/go/auth"
	"github.com/kumi-blocks/libs/kumi-core/go/errs"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/registry"
	"github.com/kumi-blocks/tools/examples/service-go/internal/errcodes"
	"github.com/kumi-blocks/tools/examples/service-go/internal/httpapi"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "exemplo:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "openapi" {
		spec, err := httpapi.ExportSpec()
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(spec)
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	var authCfg auth.Config
	err := env.Parse(&authCfg)
	if err != nil {
		return err
	}
	verifier, err := auth.NewVerifierFromConfig(authCfg)
	if err != nil {
		return err
	}
	tenants := registry.New()
	feed, err := registry.NewFileFeed(registry.FileConfig{Path: envOr("TENANCY_FEED_FILE", "/etc/kumi/tenancy/tenants.json"), Logger: logger}, tenants)
	if err != nil {
		return err
	}
	go func() {
		if err := feed.Run(context.Background()); err != nil {
			logger.Error("tenant registry stopped", "error", err)
		}
	}()
	gate, err := registry.NewGate(tenants, "exemplo")
	if err != nil {
		return err
	}
	router, err := httpapi.NewRouter(httpapi.RouterConfig{
		Verifier: verifier, Resolver: gate, Logger: logger,
		DocsMode: envOr("API_DOCS_MODE", httpapi.DocsPublic), Accounts: newMemoryAccounts(),
	})
	if err != nil {
		return err
	}
	return http.ListenAndServe(envOr("HTTP_ADDR", ":8080"), router)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type memoryAccounts struct {
	mu       sync.Mutex
	balances map[string]int64
}

func newMemoryAccounts() *memoryAccounts {
	return &memoryAccounts{balances: map[string]int64{"a": 100, "b": 0}}
}

func (m *memoryAccounts) FindBalance(_ context.Context, id string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	balance, ok := m.balances[id]
	if !ok {
		return 0, errs.Newf(errcodes.AccountNotFound, "account %s does not exist", id)
	}
	return balance, nil
}

func (m *memoryAccounts) Transfer(_ context.Context, from, to string, amount int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range []string{from, to} {
		if _, ok := m.balances[id]; !ok {
			return errs.Newf(errcodes.AccountNotFound, "account %s does not exist", id)
		}
	}
	if m.balances[from] < amount {
		return errs.Newf(errcodes.InsufficientFunds, "account %s has %d, needs %d", from, m.balances[from], amount)
	}
	m.balances[from] -= amount
	m.balances[to] += amount
	return nil
}
