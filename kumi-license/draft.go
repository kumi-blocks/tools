package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/kumi-blocks/libs/kumi-license/go/license"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/registry"
)

const (
	claimsFileName   = "claims.json"
	tenantsFileName  = "tenants.json"
	maxDraftFileSize = 16 << 20
)

// readDraft reads the zip Kanri hands out: the claims to sign and, except in the license of our own SaaS, the tenants
// file they were computed from. Nothing is recomputed, since another version or updated_at would give another hash.
func readDraft(path string) (license.License, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return license.License{}, fmt.Errorf("draft %s: %w", path, err)
	}
	defer func() { _ = archive.Close() }()
	claims, err := readDraftFile(archive, claimsFileName)
	if err != nil {
		return license.License{}, err
	}
	tenants, err := readDraftFile(archive, tenantsFileName)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return license.License{}, err
	}
	l, err := parseClaims(claims)
	if err != nil {
		return license.License{}, err
	}
	switch {
	case l.RegistrySHA256 == "" && tenants != nil:
		return license.License{}, fmt.Errorf("draft has %s and its claims have no registry_sha256", tenantsFileName)
	case l.RegistrySHA256 != "" && tenants == nil:
		return license.License{}, fmt.Errorf("draft claims have registry_sha256 and there is no %s", tenantsFileName)
	case tenants != nil:
		return l, checkPair(l, tenants)
	}
	return l, nil
}

func readDraftFile(archive *zip.ReadCloser, name string) ([]byte, error) {
	f, err := archive.Open(name)
	if err != nil {
		return nil, fmt.Errorf("draft: %w", err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxDraftFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("draft: read %s: %w", name, err)
	}
	if len(raw) > maxDraftFileSize {
		return nil, fmt.Errorf("draft: %s is larger than %d bytes", name, maxDraftFileSize)
	}
	return raw, nil
}

// parseClaims refuses a claim this version does not know, which would be left out of the signed license in silence.
func parseClaims(raw []byte) (license.License, error) {
	var l license.License
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&l); err != nil {
		return license.License{}, fmt.Errorf("draft: %s: %w", claimsFileName, err)
	}
	return l, nil
}

func checkPair(l license.License, tenants []byte) error {
	if got := license.HashRegistry(tenants); got != l.RegistrySHA256 {
		return fmt.Errorf("%w: license %s expects %q, the file has %q", license.ErrRegistryMismatch, l.ID, l.RegistrySHA256, got)
	}
	_, err := registry.ParseFile(tenants)
	return err
}
