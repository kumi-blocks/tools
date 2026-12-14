package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	serviceOutboxWorker = "core-kura-outbox-worker"
	serviceRedpanda     = "redpanda"
	serviceDevIssuer    = "dev-issuer"
	chaosScopes         = "ledger:ledgers:write ledger:assets:write ledger:accounts:write ledger:transactions:write ledger:holds:write"
)

type stack struct {
	s      settings
	logger *slog.Logger
}

func newStack(s settings, logger *slog.Logger) *stack {
	return &stack{s: s, logger: logger}
}

func (st *stack) buildCompose(ctx context.Context, args ...string) *exec.Cmd {
	base := []string{
		"compose", "-p", st.s.project,
		"-f", filepath.Join(st.s.root, "deploy", "compose", "compose.yaml"),
		"-f", filepath.Join(st.s.root, "tools", "chaos", "outbox-crash", "compose.chaos.yaml"),
		"--profile", "app",
	}
	cmd := exec.CommandContext(ctx, "docker", append(base, args...)...)
	cmd.Env = append(os.Environ(),
		"CHAOS_POSTGRES_PORT="+strconv.Itoa(st.s.postgresPort),
		"CHAOS_KAFKA_PORT="+strconv.Itoa(st.s.kafkaPort),
		"CHAOS_EDGE_PORT="+strconv.Itoa(st.s.edgePort),
	)
	return cmd
}

func (st *stack) runCompose(ctx context.Context, args ...string) error {
	cmd := st.buildCompose(ctx, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func (st *stack) bringUp(ctx context.Context) error {
	st.logger.Info("bringing up chaos stack", "project", st.s.project)
	if err := st.runCompose(ctx, "down", "-v", "--remove-orphans"); err != nil {
		return err
	}
	if err := st.runCompose(ctx, "up", "-d", "--build", "--wait"); err != nil {
		return err
	}
	return st.runCompose(ctx, "exec", "-T", serviceRedpanda, "rpk", "cluster", "config", "set", "write_caching_default", "false")
}

func (st *stack) mintToken(ctx context.Context) (string, error) {
	cmd := st.buildCompose(ctx, "exec", "-T", serviceDevIssuer, "/dev-issuer", "mint", "--tid", st.s.tenantID, "--scope", chaosScopes, "--ttl", "24h")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("mint token with %s: %w", serviceDevIssuer, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (st *stack) tearDown() {
	st.logger.Info("tearing down chaos stack", "project", st.s.project)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := st.runCompose(ctx, "down", "-v", "--remove-orphans"); err != nil {
		st.logger.Error("tear down failed", "error", err)
	}
}

func (st *stack) findContainer(ctx context.Context, service string) (string, error) {
	out, err := st.buildCompose(ctx, "ps", "-a", "-q", service).Output()
	if err != nil {
		return "", fmt.Errorf("find %s container: %w", service, err)
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		return "", fmt.Errorf("no container for %s", service)
	}
	return id, nil
}

func (st *stack) killService(ctx context.Context, service string) error {
	id, err := st.findContainer(ctx, service)
	if err != nil {
		return err
	}
	if out, err := exec.CommandContext(ctx, "docker", "kill", "-s", "KILL", id).CombinedOutput(); err != nil {
		return fmt.Errorf("kill %s: %w: %s", service, err, out)
	}
	return nil
}

func (st *stack) startService(ctx context.Context, service string) error {
	id, err := st.findContainer(ctx, service)
	if err != nil {
		return err
	}
	if out, err := exec.CommandContext(ctx, "docker", "start", id).CombinedOutput(); err != nil {
		return fmt.Errorf("start %s: %w: %s", service, err, out)
	}
	return nil
}

func (st *stack) waitHealthy(ctx context.Context, service string, timeout time.Duration) error {
	id, err := st.findContainer(ctx, service)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Health.Status}}", id).Output()
		if err == nil && strings.TrimSpace(string(out)) == "healthy" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("%s not healthy after %s", service, timeout)
}

func (st *stack) checkRunning(ctx context.Context, service string) (bool, error) {
	id, err := st.findContainer(ctx, service)
	if err != nil {
		return false, err
	}
	out, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Running}}", id).Output()
	if err != nil {
		return false, fmt.Errorf("inspect %s: %w", service, err)
	}
	return strings.TrimSpace(string(out)) == "true", nil
}
