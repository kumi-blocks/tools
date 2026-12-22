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
	"strings"
	"time"

	"github.com/kumi-blocks/libs/kumi-core/go/ids"
	"github.com/kumi-blocks/libs/kumi-license/go/license"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/registry"
)

const usage = `kumi-license: internal tool to sign Kumi licenses (ADR 22, ADR 39)

  kumi-license sign -draft draft.zip [-out license.jwt] KEY
  kumi-license issue -customer acme -deployment-id acme-prod -products kura -expires-at 2027-12-31T00:00:00Z
      [-tenants-file tenants.json] [-not-before RFC3339] [-warn-days 30] [-license-id id] [-out license.jwt] KEY
  kumi-license public-key KEY [-ensure-ring]
  kumi-license verify -file license.jwt [-tenants-file tenants.json] [-trusted-keys keys.json] [-at RFC3339]

sign takes the draft Kanri hands out (GET /kanri/v1/tenants/{id}/licenses/draft). issue is for a license without a
contract in Kanri, such as development.

KEY is -key-stdin (a PEM EC P-256 private key read from standard input) or the kumi-keys port
(KEYS_PROVIDER and its variables, ring LICENSE_SIGNING_RING, default kumi-license; -kid picks
a version of the ring, default the newest).
`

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
	tenants    string
	notBefore  string
	expiresAt  string
	warnDays   int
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
	case "sign":
		return c.runSign(ctx, args[1:])
	case "issue":
		return c.runIssue(ctx, args[1:])
	case "public-key":
		return c.runPublicKey(ctx, args[1:])
	case "verify":
		return c.runVerify(args[1:])
	default:
		return fmt.Errorf("unknown command %q: %w", args[0], errUsage)
	}
}

func (c command) runSign(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	draft := fs.String("draft", "", "draft zip from Kanri")
	kf := registerKeyFlags(fs)
	output := fs.String("out", "", "output file (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *draft == "" {
		return errors.New("-draft is required")
	}
	l, err := readDraft(*draft)
	if err != nil {
		return err
	}
	return c.signLicense(ctx, l, kf, *output)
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
	return c.signLicense(ctx, l, kf, *output)
}

func (c command) signLicense(ctx context.Context, l license.License, kf *keyFlags, output string) error {
	signer, err := c.openSigner(ctx, kf)
	if err != nil {
		return err
	}
	raw, err := license.Issue(ctx, signer, l)
	if err != nil {
		return err
	}
	if output == "" {
		_, err = c.out.Write(raw)
	} else {
		err = os.WriteFile(output, raw, 0o600)
	}
	if err != nil {
		return err
	}
	c.logger.InfoContext(ctx, "license signed", "license_id", l.ID, "customer", l.Customer, "products", l.Products,
		"not_before", l.NotBefore, "expires_at", l.ExpiresAt, "registry_sha256", l.RegistrySHA256, "kid", signer.KeyID(), "file", output)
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
	tenantsFile := fs.String("tenants-file", "", "tenants file delivered with the license")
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
	if err := c.verifyTenantsFile(l, *tenantsFile); err != nil {
		return err
	}
	return c.writeJSON(l)
}

func (c command) verifyTenantsFile(l license.License, path string) error {
	if path == "" {
		if l.RegistrySHA256 != "" {
			c.logger.Warn("the license has a tenants file and it was not checked, pass -tenants-file", "license_id", l.ID)
		}
		return nil
	}
	tenants, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return checkPair(l, tenants)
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
	fs.StringVar(&lf.tenants, "tenants-file", "", "tenants file the license is for, where TENANCY_FEED=file")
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
		WarnDays:     lf.warnDays,
	}
	if l.ID == "" {
		l.ID = ids.NewV7().String()
	}
	var err error
	if lf.tenants != "" {
		if l.RegistrySHA256, err = hashTenantsFile(lf.tenants); err != nil {
			return license.License{}, fmt.Errorf("-tenants-file: %w", err)
		}
	}
	if l.NotBefore, err = parseTime(lf.notBefore, now.Truncate(time.Second)); err != nil {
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

func hashTenantsFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if _, err := registry.ParseFile(raw); err != nil {
		return "", err
	}
	return license.HashRegistry(raw), nil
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
