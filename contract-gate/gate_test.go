package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const contract = "api/v1.yaml"

const (
	withBoth = `openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /a: {get: {operationId: a, responses: {"200": {description: ok}}}}
  /b: {get: {operationId: b, responses: {"200": {description: ok}}}}
`
	withA = `openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /a: {get: {operationId: a, responses: {"200": {description: ok}}}}
`
	withAChanged = `openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /a:
    get:
      operationId: a
      parameters: [{name: q, in: query, required: true, schema: {type: string}}]
      responses: {"200": {description: ok}}
`
	withThree = withBoth + `  /c: {get: {operationId: c, responses: {"200": {description: ok}}}}
`
)

type repo struct {
	t   *testing.T
	dir string
}

// newRepo starts a branch "work" from a develop that serves /a and /b.
func newRepo(t *testing.T) repo {
	t.Helper()
	r := repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "develop")
	r.git("config", "user.name", "t")
	r.git("config", "user.email", "t@example.com")
	r.git("config", "commit.gpgsign", "false")
	r.commit(withBoth, "start")
	r.git("switch", "-q", "-c", "work")
	return r
}

func (r repo) git(args ...string) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r repo) write(doc string) {
	r.t.Helper()
	path := filepath.Join(r.dir, contract)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r repo) commit(doc, message string) {
	r.t.Helper()
	r.write(doc)
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

func (r repo) check() (string, error) {
	r.t.Helper()
	var out bytes.Buffer
	err := gate{repo: r.dir, base: "develop", contract: contract, out: &out}.check(r.t.Context())
	return out.String(), err
}

func (r repo) mustPass() string {
	r.t.Helper()
	out, err := r.check()
	if err != nil {
		r.t.Fatalf("refused: %v\n%s", err, out)
	}
	return out
}

func (r repo) mustRefuse(says string) {
	r.t.Helper()
	out, err := r.check()
	if !errors.Is(err, errUndeclared) {
		r.t.Fatalf("want a break without a reason, got %v\n%s", err, out)
	}
	if !strings.Contains(out, says) {
		r.t.Errorf("the output does not say %q:\n%s", says, out)
	}
}

func TestAChangeThatBreaksNothingPasses(t *testing.T) {
	r := newRepo(t)
	r.mustPass()
	r.commit(withThree, "one more route")
	r.mustPass()
}

func TestABreakNeedsAReasonInItsCommit(t *testing.T) {
	r := newRepo(t)
	r.commit(withA, "drop b")
	r.mustRefuse("drop b, without a reason")

	r.git("commit", "-q", "--amend", "-m", "drop b\n\nApi-Breaking: nobody calls it")
	if out := r.mustPass(); !strings.Contains(out, "drop b, declared: nobody calls it") {
		t.Errorf("the reason is not in the output:\n%s", out)
	}
}

func TestAnEmptyReasonIsNoReason(t *testing.T) {
	r := newRepo(t)
	r.commit(withA, "drop b\n\nApi-Breaking: ")
	r.mustRefuse("without a reason")
}

func TestTheReasonOfOneCommitDoesNotCoverAnother(t *testing.T) {
	r := newRepo(t)
	r.commit(withA, "drop b\n\nApi-Breaking: nobody calls it")
	r.commit(withAChanged, "ask for q")
	r.mustRefuse("ask for q, without a reason")
}

func TestAReasonInACommitThatDoesNotTouchTheContractDoesNotCount(t *testing.T) {
	r := newRepo(t)
	r.commit(withA, "drop b")
	r.git("commit", "-q", "--allow-empty", "-m", "other\n\nApi-Breaking: nobody calls it")
	r.mustRefuse("drop b, without a reason")
}

func TestABreakNotCommittedYetIsRefused(t *testing.T) {
	r := newRepo(t)
	r.write(withA)
	r.mustRefuse("not committed yet")
}

func TestABreakUndoneBeforeThePushPasses(t *testing.T) {
	r := newRepo(t)
	r.commit(withA, "drop b")
	r.commit(withBoth, "bring b back")
	r.mustPass()
}

func TestWhatArrivedInDevelopMeanwhileIsNotARemoval(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-q", "develop")
	r.commit(withThree, "c")
	r.git("switch", "-q", "work")
	r.mustPass()
}

func TestAContractRemovedOrNew(t *testing.T) {
	r := newRepo(t)
	r.git("rm", "-q", contract)
	r.git("commit", "-q", "-m", "drop it")
	r.mustRefuse("the contract was removed")

	r.git("switch", "-q", "-C", "develop")
	r.git("switch", "-q", "-c", "again")
	r.commit(withA, "a new contract")
	r.mustPass()
}

func TestABrokenDocumentOrAnUnknownBaseIsAnError(t *testing.T) {
	r := newRepo(t)
	r.write("openapi: [")
	if out, err := r.check(); err == nil || errors.Is(err, errUndeclared) {
		t.Errorf("a document that does not parse: %v\n%s", err, out)
	}
	err := gate{repo: r.dir, base: "nowhere", contract: contract, out: &bytes.Buffer{}}.check(t.Context())
	if err == nil {
		t.Error("an unknown base passed")
	}
}
