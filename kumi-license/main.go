package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kumi-blocks/libs/kumi-core/go/ids"
	"github.com/kumi-blocks/libs/kumi-license/go/license"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/tenancy"
)

const usage = `kumi-license: internal tool to issue Kumi licenses and the BYOC tenants file (ADR 22)

  kumi-license issue -customer acme -deployment-id acme-prod -products kura,nagare -expires-at 2027-12-31T00:00:00Z
      [-not-before RFC3339] [-warn-days 30] [-plugins a,b] [-license-id id] [-out license.jwt] KEY
  kumi-license issue-byoc -tenant-id <uuid> [-tenant-status active] -out-dir <dir> <the license flags of issue> KEY
  kumi-license write-tenants -tenant-id <uuid> -products kura,nagare [-tenant-status suspended] -out tenants.json
  kumi-license public-key KEY [-ensure-ring]
  kumi-license verify -file license.jwt [-trusted-keys keys.json] [-at RFC3339]

KEY is -key-stdin (a PEM EC P-256 private key read from standard input) or the kumi-keys port
(KEYS_PROVIDER and its variables, ring LICENSE_SIGNING_RING, default kumi-license; -kid picks
a version of the ring, default the newest).
`

const (
	licenseFileName = "license.jwt"
	tenantsFileName = "tenants.json"
)

var errUsage = errors.New(strings.TrimSpace(usage))

type command struct {
	lookup func(string) (string, bool)
	stdin  io.Reader
	out    io.Writer
	logger *slog.Logger
	now    func() time.Time
}

type licenseFlags struct {
	id         string
	customer   string
	deployment string
	products   string
	plugins    string
	notBefore  string
	expiresAt  string
	warnDays   int
}

type byocSummary struct {
	LicenseID    string    `json:"license_id"`
	TenantID     string    `json:"tenant_id"`
	KeyID        string    `json:"kid"`
	Customer     string    `json:"customer"`
	DeploymentID string    `json:"deployment_id"`
	Products     []string  `json:"products"`
	NotBefore    time.Time `json:"not_before"`
	ExpiresAt    time.Time `json:"expires_at"`
	Files        []string  `json:"files"`
}

func main() {
	cmd := command{
		lookup: os.LookupEnv,
		stdin:  os.Stdin,
		out:    os.Stdout,
		logger: slog.New(slog.NewJSONHandler(os.Stderr, nil)),
		now:    func() time.Time { return time.Now().UTC() },
	}
	if err := cmd.run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "kumi-license:", err)
		os.Exit(1)
	}
}

func (c command) run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "issue":
		return c.runIssue(ctx, args[1:])
	case "issue-byoc":
		return c.runIssueBYOC(ctx, args[1:])
	case "write-tenants":
		return c.runWriteTenants(args[1:])
	case "public-key":
		return c.runPublicKey(ctx, args[1:])
	case "verify":
		return c.runVerify(args[1:])
	default:
		return fmt.Errorf("unknown command %q: %w", args[0], errUsage)
	}
}

func (c command) runIssue(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	lf := registerLicenseFlags(fs)
	kf := registerKeyFlags(fs)
	output := fs.String("out", "", "output file (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	l, err := lf.buildLicense(c.now())
	if err != nil {
		return err
	}
	signer, err := c.openSigner(ctx, kf)
	if err != nil {
		return err
	}
	raw, err := license.Issue(ctx, signer, l)
	if err != nil {
		return err
	}
	if *output == "" {
		_, err = c.out.Write(raw)
		return err
	}
	if err := os.WriteFile(*output, raw, 0o600); err != nil {
		return err
	}
	c.logger.InfoContext(ctx, "license issued", "license_id", l.ID, "kid", signer.KeyID(), "file", *output)
	return nil
}

func (c command) runIssueBYOC(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("issue-byoc", flag.ContinueOnError)
	lf := registerLicenseFlags(fs)
	kf := registerKeyFlags(fs)
	tenantID := fs.String("tenant-id", "", "tenant id, the same on every renewal")
	status := fs.String("tenant-status", string(tenancy.StatusActive), "tenant status")
	outDir := fs.String("out-dir", "", "directory for license.jwt and tenants.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *outDir == "" {
		return errors.New("-out-dir is required")
	}
	now := c.now()
	l, err := lf.buildLicense(now)
	if err != nil {
		return err
	}
	record, err := buildRecord(*tenantID, *status, l.Products, now)
	if err != nil {
		return err
	}
	signer, err := c.openSigner(ctx, kf)
	if err != nil {
		return err
	}
	raw, err := license.Issue(ctx, signer, l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o700); err != nil {
		return err
	}
	licensePath, tenantsPath := filepath.Join(*outDir, licenseFileName), filepath.Join(*outDir, tenantsFileName)
	if err := writeNewFile(licensePath, raw); err != nil {
		return err
	}
	if err := writeTenantsFile(tenantsPath, record); err != nil {
		return err
	}
	c.logger.InfoContext(ctx, "byoc package issued", "license_id", l.ID, "tenant_id", record.TenantID.String(), "kid", signer.KeyID(), "dir", *outDir)
	return c.writeJSON(byocSummary{
		LicenseID:    l.ID,
		TenantID:     record.TenantID.String(),
		KeyID:        signer.KeyID(),
		Customer:     l.Customer,
		DeploymentID: l.DeploymentID,
		Products:     l.Products,
		NotBefore:    l.NotBefore,
		ExpiresAt:    l.ExpiresAt,
		Files:        []string{licensePath, tenantsPath},
	})
}

func (c command) runWriteTenants(args []string) error {
	fs := flag.NewFlagSet("write-tenants", flag.ContinueOnError)
	tenantID := fs.String("tenant-id", "", "tenant id")
	products := fs.String("products", "", "comma-separated products, the same as the license")
	status := fs.String("tenant-status", string(tenancy.StatusActive), "tenant status")
	output := fs.String("out", "", "output file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *output == "" {
		return errors.New("-out is required")
	}
	record, err := buildRecord(*tenantID, *status, splitList(*products), c.now())
	if err != nil {
		return err
	}
	if err := writeTenantsFile(*output, record); err != nil {
		return err
	}
	c.logger.Info("tenants file written", "tenant_id", record.TenantID.String(), "status", string(record.Status), "file", *output)
	return nil
}

func (c command) runPublicKey(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("public-key", flag.ContinueOnError)
	kf := registerKeyFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	signer, err := c.openSigner(ctx, kf)
	if err != nil {
		return err
	}
	entry, err := license.BuildTrustedKey(signer.publicKey)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.out, "%s\n", entry)
	return err
}

func (c command) runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	file := fs.String("file", "", "license file")
	trusted := fs.String("trusted-keys", "", "trusted keys JSON (default: the keys embedded in kumi-license)")
	at := fs.String("at", "", "RFC3339 instant to check the dates at (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	moment, err := parseTime(*at, c.now())
	if err != nil {
		return fmt.Errorf("-at: %w", err)
	}
	keys, err := loadTrustedKeys(*trusted)
	if err != nil {
		return err
	}
	verifier, err := license.NewVerifier(keys)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	l, err := verifier.Verify(raw)
	if err != nil {
		return err
	}
	switch {
	case moment.Before(l.NotBefore):
		return fmt.Errorf("license %s is not valid before %s", l.ID, l.NotBefore.Format(time.RFC3339))
	case !moment.Before(l.ExpiresAt):
		return fmt.Errorf("license %s expired at %s", l.ID, l.ExpiresAt.Format(time.RFC3339))
	}
	return c.writeJSON(l)
}

func (c command) writeJSON(v any) error {
	enc := json.NewEncoder(c.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func registerLicenseFlags(fs *flag.FlagSet) *licenseFlags {
	lf := &licenseFlags{}
	fs.StringVar(&lf.id, "license-id", "", "license id (default: a new UUIDv7)")
	fs.StringVar(&lf.customer, "customer", "", "customer name")
	fs.StringVar(&lf.deployment, "deployment-id", "", "deployment id")
	fs.StringVar(&lf.products, "products", "", "comma-separated products")
	fs.StringVar(&lf.plugins, "plugins", "", "comma-separated plugins")
	fs.StringVar(&lf.notBefore, "not-before", "", "RFC3339 start (default: now)")
	fs.StringVar(&lf.expiresAt, "expires-at", "", "RFC3339 expiry")
	fs.IntVar(&lf.warnDays, "warn-days", license.DefaultWarnDays, "days of warning before expiry")
	return lf
}

func (lf *licenseFlags) buildLicense(now time.Time) (license.License, error) {
	l := license.License{
		ID:           lf.id,
		Customer:     lf.customer,
		DeploymentID: lf.deployment,
		Products:     splitList(lf.products),
		Plugins:      splitList(lf.plugins),
		WarnDays:     lf.warnDays,
	}
	if l.ID == "" {
		l.ID = ids.NewV7().String()
	}
	var err error
	if l.NotBefore, err = parseTime(lf.notBefore, now); err != nil {
		return license.License{}, fmt.Errorf("-not-before: %w", err)
	}
	if l.ExpiresAt, err = parseTime(lf.expiresAt, time.Time{}); err != nil {
		return license.License{}, fmt.Errorf("-expires-at: %w", err)
	}
	if err := l.Validate(); err != nil {
		return license.License{}, err
	}
	return l, nil
}

func loadTrustedKeys(path string) (license.TrustedKeys, error) {
	if path == "" {
		return license.LoadEmbeddedKeys()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return license.ParseTrustedKeys(raw)
}

func writeNewFile(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseTime(s string, fallback time.Time) (time.Time, error) {
	if s == "" {
		return fallback, nil
	}
	return time.Parse(time.RFC3339, s)
}
