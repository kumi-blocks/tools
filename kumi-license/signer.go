package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	"github.com/kumi-blocks/libs/kumi-keys/go/keys"
	"github.com/kumi-blocks/libs/kumi-keys/go/keys/localkey"
	"github.com/kumi-blocks/libs/kumi-keys/go/keys/vaulttransit"
)

const (
	envSigningRing = "LICENSE_SIGNING_RING"
	defaultRing    = "kumi-license"
	maxKeySize     = 16 << 10
)

var factories = []keys.Factory{localkey.Factory{}, vaulttransit.Factory{}}

type keyFlags struct {
	stdin      bool
	kid        string
	ensureRing bool
}

type licenseSigner struct {
	kid       string
	publicKey *ecdsa.PublicKey
	sign      func(ctx context.Context, input []byte) ([]byte, error)
}

func (s *licenseSigner) KeyID() string { return s.kid }

func (s *licenseSigner) Sign(ctx context.Context, input []byte) ([]byte, error) {
	return s.sign(ctx, input)
}

func registerKeyFlags(fs *flag.FlagSet) *keyFlags {
	kf := &keyFlags{}
	fs.BoolVar(&kf.stdin, "key-stdin", false, "read the PEM EC P-256 signing key from standard input")
	fs.StringVar(&kf.kid, "kid", "", "kumi-keys: version of the ring to sign with (default: the newest)")
	fs.BoolVar(&kf.ensureRing, "ensure-ring", false, "kumi-keys: create the ring if it does not exist")
	return kf
}

func (c command) openSigner(ctx context.Context, kf *keyFlags) (*licenseSigner, error) {
	provider, hasProvider := c.lookup("KEYS_PROVIDER")
	hasProvider = hasProvider && provider != ""
	switch {
	case kf.stdin && hasProvider:
		return nil, errors.New("choose one signing key source: -key-stdin or KEYS_PROVIDER")
	case kf.stdin:
		return readStdinSigner(c.stdin)
	case !hasProvider:
		return nil, errors.New("set -key-stdin or KEYS_PROVIDER to choose the license signing key")
	}
	cfg, err := keys.ConfigFromLookup(c.lookup)
	if err != nil {
		return nil, err
	}
	ring := defaultRing
	if v, ok := c.lookup(envSigningRing); ok && v != "" {
		ring = v
	}
	return openKeysSigner(ctx, cfg, ring, kf)
}

func readStdinSigner(stdin io.Reader) (*licenseSigner, error) {
	raw, err := io.ReadAll(io.LimitReader(stdin, maxKeySize))
	if err != nil {
		return nil, fmt.Errorf("read signing key from stdin: %w", err)
	}
	defer clear(raw)
	key, err := parsePrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("signing key from stdin: %w", err)
	}
	kid, err := keys.BuildKeyID(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	sign := func(_ context.Context, input []byte) ([]byte, error) {
		digest := sha256.Sum256(input)
		r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
		if err != nil {
			return nil, err
		}
		return keys.EncodeES256Signature(r, s)
	}
	return &licenseSigner{kid: kid, publicKey: &key.PublicKey, sign: sign}, nil
}

func parsePrivateKey(raw []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("not a PEM private key")
	}
	defer clear(block.Bytes)
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return checkCurve(key)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("not a PKCS#8 or SEC 1 private key")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("want an EC P-256 key, got %T", parsed)
	}
	return checkCurve(key)
}

func checkCurve(key *ecdsa.PrivateKey) (*ecdsa.PrivateKey, error) {
	if key.Curve != elliptic.P256() {
		return nil, errors.New("want an EC P-256 key")
	}
	return key, nil
}

func openKeysSigner(ctx context.Context, cfg keys.Config, ring string, kf *keyFlags) (*licenseSigner, error) {
	backend, err := openBackend(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if kf.ensureRing {
		if ensureErr := backend.EnsureRing(ctx, ring, keys.ES256); ensureErr != nil {
			return nil, ensureErr
		}
	}
	versions, err := backend.ListVersions(ctx, ring)
	if err != nil {
		return nil, err
	}
	version, err := pickVersion(versions, ring, kf.kid)
	if err != nil {
		return nil, err
	}
	pub, ok := version.PublicKey.(*ecdsa.PublicKey)
	if !ok || version.Algorithm != keys.ES256 {
		return nil, fmt.Errorf("ring %q key %s is not ES256", ring, version.KID)
	}
	sign := func(ctx context.Context, input []byte) ([]byte, error) {
		return backend.Sign(ctx, ring, version.KID, input)
	}
	return &licenseSigner{kid: version.KID, publicKey: pub, sign: sign}, nil
}

func pickVersion(versions []keys.SigningKeyVersion, ring, kid string) (keys.SigningKeyVersion, error) {
	if len(versions) == 0 {
		return keys.SigningKeyVersion{}, fmt.Errorf("ring %q has no signing key", ring)
	}
	if kid == "" {
		return slices.MaxFunc(versions, func(a, b keys.SigningKeyVersion) int { return a.CreatedAt.Compare(b.CreatedAt) }), nil
	}
	i := slices.IndexFunc(versions, func(v keys.SigningKeyVersion) bool { return v.KID == kid })
	if i < 0 {
		return keys.SigningKeyVersion{}, fmt.Errorf("ring %q has no key %q", ring, kid)
	}
	return versions[i], nil
}

func openBackend(ctx context.Context, cfg keys.Config) (keys.Backend, error) {
	for _, f := range factories {
		if f.Name() == cfg.Provider {
			return f.Open(ctx, cfg)
		}
	}
	return nil, fmt.Errorf("no key provider %q", cfg.Provider)
}
