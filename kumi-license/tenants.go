package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kumi-blocks/libs/kumi-core/go/ids"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/registry"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/tenancy"
)

func buildRecord(tenantID, status string, products []string, now time.Time) (registry.Record, error) {
	if tenantID == "" {
		return registry.Record{}, errors.New("-tenant-id is required: keep the tenant of the contract on every renewal")
	}
	id, err := ids.Parse(tenantID)
	if err != nil || id.IsNil() {
		return registry.Record{}, fmt.Errorf("-tenant-id %q is not a UUID", tenantID)
	}
	if len(products) == 0 {
		return registry.Record{}, errors.New("-products must list at least one product")
	}
	entitlements := make(map[string]tenancy.Entitlement, len(products))
	for _, p := range products {
		entitlements[p] = tenancy.Entitlement{}
	}
	record := registry.Record{
		TenantID:  id,
		Version:   now.Unix(),
		Status:    tenancy.Status(status),
		Products:  entitlements,
		UpdatedAt: now,
	}
	if err := record.Validate(); err != nil {
		return registry.Record{}, err
	}
	return record, nil
}

func writeTenantsFile(path string, record registry.Record) error {
	raw, err := json.MarshalIndent([]registry.Record{record}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeNewFile(path, append(raw, '\n')); err != nil {
		return err
	}
	if _, err := registry.ReadFile(path); err != nil {
		return fmt.Errorf("written tenants file is not readable by kumi-tenancy: %w", err)
	}
	return nil
}
