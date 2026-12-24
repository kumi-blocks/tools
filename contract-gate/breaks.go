package main

import (
	"fmt"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/oasdiff/oasdiff/checker"
	"github.com/oasdiff/oasdiff/diff"
	"github.com/oasdiff/oasdiff/load"
)

// findBreaks says what oasdiff calls an error between two contracts, as "oasdiff breaking --fail-on ERR" does in
// openapi-publish.yml. A contract that was not there breaks nobody, and one that is gone breaks everybody.
func findBreaks(before, after []byte) ([]string, error) {
	if before == nil {
		return nil, nil
	}
	if after == nil {
		return []string{"the contract was removed"}, nil
	}
	old, err := load.NewSpecInfoFromData(openapi3.NewLoader(), before, "before")
	if err != nil {
		return nil, fmt.Errorf("read the contract before the change: %w", err)
	}
	current, err := load.NewSpecInfoFromData(openapi3.NewLoader(), after, "after")
	if err != nil {
		return nil, fmt.Errorf("read the contract after the change: %w", err)
	}
	report, sources, err := diff.GetWithOperationsSourcesMap(diff.NewConfig(), old, current)
	if err != nil {
		return nil, fmt.Errorf("compare the contracts: %w", err)
	}
	var broken []string
	say := checker.NewDefaultLocalizer()
	for _, change := range checker.CheckBackwardCompatibility(checker.NewConfig(checker.GetAllChecks()), report, sources) {
		if change.GetLevel() == checker.ERR {
			broken = append(broken, fmt.Sprintf("%s %s: %s", change.GetOperation(), change.GetPath(), change.GetUncolorizedText(say)))
		}
	}
	return broken, nil
}
