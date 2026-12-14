package errcatalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newDefinition(code, name string, status int) Definition {
	return Definition{Code: code, Name: name, Status: status, GRPC: 9, Title: "t"}
}

func newCatalog(prefix string, defs ...Definition) Catalog {
	return Catalog{Source: strings.ToLower(prefix) + "/errors.yaml", Prefix: prefix, Errors: defs}
}

func TestValidateAllRejectsDuplicatedAndSkippedCodes(t *testing.T) {
	err := ValidateAll([]Catalog{newCatalog("KURA",
		newDefinition("KURA-0001", "a", 422),
		newDefinition("KURA-0001", "b", 422),
		newDefinition("KURA-0005", "c", 422),
	)})
	if err == nil || !strings.Contains(err.Error(), "KURA-0001: duplicated code") || !strings.Contains(err.Error(), "KURA-0005: out of sequence, expected KURA-0002") {
		t.Fatalf("got %v", err)
	}
}

func TestValidateAllRejectsPrefixOfAnotherCatalog(t *testing.T) {
	err := ValidateAll([]Catalog{newCatalog("KURA",
		newDefinition("KURA-0001", "a", 422),
		newDefinition("KUMI-0016", "b", 422),
	)})
	if err == nil || !strings.Contains(err.Error(), "kura/errors.yaml: KUMI-0016: prefix KUMI does not belong to this catalog") {
		t.Fatalf("got %v", err)
	}
}

func TestValidateAllRejectsEntryWithoutCode(t *testing.T) {
	err := ValidateAll([]Catalog{newCatalog("KURA", newDefinition("", "a", 422))})
	if err == nil || !strings.Contains(err.Error(), "a: no code yet, run make api-generate") {
		t.Fatalf("got %v", err)
	}
}

func TestValidateAllAllowsSameNameInDifferentCatalogs(t *testing.T) {
	err := ValidateAll([]Catalog{
		newCatalog("KUMI", newDefinition("KUMI-0001", "not_found", 404)),
		newCatalog("KURA", newDefinition("KURA-0001", "not_found", 404)),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateAllRejectsSamePrefixTwice(t *testing.T) {
	c := newCatalog("KURA", newDefinition("KURA-0001", "a", 422))
	if err := ValidateAll([]Catalog{c, c}); err == nil || !strings.Contains(err.Error(), "prefix KURA already used") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckCompatibilityRejectsRemovalAndStatusChange(t *testing.T) {
	previous := newCatalog("KURA", newDefinition("KURA-0001", "a", 422), newDefinition("KURA-0002", "b", 409))
	current := newCatalog("KURA", newDefinition("KURA-0001", "a", 400))
	err := CheckCompatibility(previous, current)
	if err == nil || !strings.Contains(err.Error(), "KURA-0001: changed from a/422/9 to a/400/9") || !strings.Contains(err.Error(), "KURA-0002: removed") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckCompatibilityRejectsRename(t *testing.T) {
	previous := newCatalog("KURA", newDefinition("KURA-0001", "a", 422))
	current := newCatalog("KURA", newDefinition("KURA-0001", "renamed", 422))
	if err := CheckCompatibility(previous, current); err == nil || !strings.Contains(err.Error(), "KURA-0001: changed from a/422/9 to renamed/422/9") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckCompatibilityRejectsGoNameAndPrefixChange(t *testing.T) {
	previous := newCatalog("KUMI", newDefinition("KUMI-0001", "internal_error", 500))
	renamed := newDefinition("KUMI-0001", "internal_error", 500)
	renamed.GoName = "Internal"
	if err := CheckCompatibility(previous, newCatalog("KUMI", renamed)); err == nil || !strings.Contains(err.Error(), "go_name changed from InternalError to Internal") {
		t.Fatalf("got %v", err)
	}
	if err := CheckCompatibility(previous, newCatalog("KUMO")); err == nil || !strings.Contains(err.Error(), "prefix changed from KUMI to KUMO") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckCompatibilityAllowsAdditions(t *testing.T) {
	previous := newCatalog("KURA", newDefinition("KURA-0001", "a", 422))
	current := newCatalog("KURA", newDefinition("KURA-0001", "a", 422), newDefinition("KURA-0002", "b", 409))
	if err := CheckCompatibility(previous, current); err != nil {
		t.Fatal(err)
	}
}

func TestParseReadsPrefix(t *testing.T) {
	c, err := Parse([]byte("prefix: KURA\nerrors:\n  - {code: KURA-0001, name: a, status: 422, grpc: 9, title: t}\n"), "api/errors.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Prefix != "KURA" || c.Block() != "kura" || len(c.Errors) != 1 {
		t.Fatalf("got %+v", c)
	}
}

func TestParseRejectsUnknownFieldsAndBadPrefix(t *testing.T) {
	if _, err := Parse([]byte("prefix: KURA\nerrors:\n  - {code: KURA-0001, nome: a}\n"), "x"); err == nil {
		t.Fatal("expected error for unknown field")
	}
	if _, err := Parse([]byte("prefix: kura\nerrors: []\n"), "x"); err == nil {
		t.Fatal("expected error for lower case prefix")
	}
}

func TestCheckReferencesRejectsUnknownCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(path, []byte("x-kumi-error-codes: [KURA-0001, KURA-0002, KUMI-0001]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := CheckReferences([]Catalog{
		newCatalog("KURA", newDefinition("KURA-0001", "a", 422)),
		newCatalog("KUMI", newDefinition("KUMI-0001", "b", 400)),
	}, []string{path})
	if err == nil || !strings.Contains(err.Error(), "unknown code KURA-0002") || strings.Contains(err.Error(), "KUMI-0001") {
		t.Fatalf("got %v", err)
	}
}

func TestAssignCodesAppendsNextNumberToFlowAndBlockEntries(t *testing.T) {
	raw := `prefix: KURA
errors:
  - {code: KURA-0001, name: a, status: 422, grpc: 9, title: "A"}
  # comment kept
  - {code: KURA-0002, name: b, status: 409, grpc: 9, title: "B"}
  - {name: c, status: 422, grpc: 9, title: "C"}
  - name: d
    status: 422
    grpc: 3
    title: "D"
`
	got, assigned, err := AssignCodes([]byte(raw), "api/errors.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := `prefix: KURA
errors:
  - {code: KURA-0001, name: a, status: 422, grpc: 9, title: "A"}
  # comment kept
  - {code: KURA-0002, name: b, status: 409, grpc: 9, title: "B"}
  - {code: KURA-0003, name: c, status: 422, grpc: 9, title: "C"}
  - code: KURA-0004
    name: d
    status: 422
    grpc: 3
    title: "D"
`
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if strings.Join(assigned, ",") != "KURA-0003 c,KURA-0004 d" {
		t.Fatalf("assigned %v", assigned)
	}
	c, err := Parse(got, "api/errors.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAll([]Catalog{c}); err != nil {
		t.Fatal(err)
	}
}

func TestAssignCodesKeepsFileUntouchedWhenEveryEntryHasACode(t *testing.T) {
	raw := "prefix: KUMI\nerrors:\n  - {code: KUMI-0001, name: a, status: 400, grpc: 3, title: \"A\"}\n"
	got, assigned, err := AssignCodes([]byte(raw), "errors.yaml")
	if err != nil || len(assigned) != 0 || string(got) != raw {
		t.Fatalf("got %q %v %v", got, assigned, err)
	}
}

func TestAssignCodesRejectsEmptyCodeKey(t *testing.T) {
	raw := "prefix: KURA\nerrors:\n  - {code: \"\", name: a, status: 400, grpc: 3, title: \"A\"}\n"
	if _, _, err := AssignCodes([]byte(raw), "errors.yaml"); err == nil || !strings.Contains(err.Error(), "leave the code key out") {
		t.Fatalf("got %v", err)
	}
}
