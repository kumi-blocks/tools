package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const trailer = "Api-Breaking"

var errUndeclared = errors.New("the contract breaks and no commit says why")

type gate struct {
	repo     string
	base     string
	contract string
	out      io.Writer
}

// check starts from the merge base, and not from the tip of develop: what arrived there meanwhile is not a removal of
// this branch.
func (g gate) check(ctx context.Context) error {
	start, err := g.git(ctx, "merge-base", g.base, "HEAD")
	if err != nil {
		return err
	}
	before, err := g.contractAt(ctx, start)
	if err != nil {
		return err
	}
	now, err := g.contractInTree()
	if err != nil {
		return err
	}
	broken, err := findBreaks(before, now)
	if err != nil {
		return err
	}
	if len(broken) == 0 {
		g.printf("contract-gate: %s breaks nothing since %s\n", g.contract, g.base)
		return nil
	}
	g.printf("contract-gate: %s breaks since %s:\n", g.contract, g.base)
	g.list(broken)

	declared, undeclared, err := g.judgeCommits(ctx, start, now)
	if err != nil {
		return err
	}
	// A break that no commit shows alone still needs a reason.
	if undeclared || declared == 0 {
		return fmt.Errorf("%w: add a line \"%s: <reason>\" to the end of the message of each commit above that breaks it (git commit --amend, or git rebase for an older one)", errUndeclared, trailer)
	}
	return nil
}

// judgeCommits asks each commit for its own reason, so that the reason of one does not cover an accident of another.
func (g gate) judgeCommits(ctx context.Context, start string, now []byte) (declared int, undeclared bool, err error) {
	commits, err := g.git(ctx, "rev-list", "--reverse", "--first-parent", start+"..HEAD", "--", g.contract)
	if err != nil {
		return 0, false, err
	}
	for _, commit := range strings.Fields(commits) {
		broken, breaksErr := g.breaksOf(ctx, commit)
		if breaksErr != nil {
			return 0, false, breaksErr
		}
		if len(broken) == 0 {
			continue
		}
		name, nameErr := g.git(ctx, "log", "-1", "--format=%h %s", commit)
		if nameErr != nil {
			return 0, false, nameErr
		}
		reason, reasonErr := g.git(ctx, "log", "-1", "--format=%(trailers:key="+trailer+",valueonly,separator=%x3B )", commit)
		if reasonErr != nil {
			return 0, false, reasonErr
		}
		if reason != "" {
			declared++
			g.printf("  %s, declared: %s\n", name, reason)
			continue
		}
		undeclared = true
		g.printf("  %s, without a reason:\n", name)
		g.list(broken)
	}

	head, err := g.contractAt(ctx, "HEAD")
	if err != nil {
		return 0, false, err
	}
	pending, err := findBreaks(head, now)
	if err != nil {
		return 0, false, err
	}
	if len(pending) > 0 {
		undeclared = true
		g.printf("  a change not committed yet:\n")
		g.list(pending)
	}
	return declared, undeclared, nil
}

func (g gate) breaksOf(ctx context.Context, commit string) ([]string, error) {
	before, err := g.contractAt(ctx, commit+"^")
	if err != nil {
		return nil, err
	}
	after, err := g.contractAt(ctx, commit)
	if err != nil {
		return nil, err
	}
	return findBreaks(before, after)
}

// contractAt answers nil when the commit does not have the contract.
func (g gate) contractAt(ctx context.Context, commit string) ([]byte, error) {
	found, err := g.git(ctx, "ls-tree", "--name-only", commit, "--", g.contract)
	if err != nil || found == "" {
		return nil, err
	}
	doc, err := g.git(ctx, "show", commit+":./"+g.contract)
	return []byte(doc), err
}

func (g gate) contractInTree() ([]byte, error) {
	doc, err := os.ReadFile(filepath.Join(g.repo, g.contract))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return doc, err
}

func (g gate) list(broken []string) {
	for _, b := range broken {
		g.printf("    %s\n", b)
	}
}

func (g gate) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(g.out, format, args...)
}
