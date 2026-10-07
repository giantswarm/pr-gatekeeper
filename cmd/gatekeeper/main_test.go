package main

import (
	"path/filepath"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v92/github"

	"github.com/giantswarm/pr-gatekeeper/internal/github"
	"github.com/giantswarm/pr-gatekeeper/internal/results"
)

// fakeChecks maps check names to the check runs posted for them, in creation
// order.
type fakeChecks map[string][]*gogithub.CheckRun

func (f fakeChecks) GetCheck(checkName string) (*gogithub.CheckRun, error) {
	return github.MostRecent(f[checkName]), nil
}

func run(id int64, conclusion string) *gogithub.CheckRun {
	checkRun := &gogithub.CheckRun{ID: &id}
	if conclusion != "" {
		checkRun.Conclusion = &conclusion
	}
	return checkRun
}

func TestCheckVclusterAppTests(t *testing.T) {
	t.Setenv("CONFIG_FILE", filepath.Join("..", "..", "config.yaml"))

	vcluster := "App E2E Test Suites - vcluster"
	capa := "App E2E Test Suites - capa"
	capz := "App E2E Test Suites - capz"

	testCases := []struct {
		name        string
		checks      fakeChecks
		substitutes []string
		passing     bool
		messages    []string
	}{
		{
			name:        "vcluster passed",
			checks:      fakeChecks{vcluster: {run(1, "success")}},
			substitutes: []string{"capa"},
			passing:     true,
			messages:    []string{"✅ Check Run `App E2E Test Suites - vcluster` is required and has completed successfully"},
		},
		{
			name:        "vcluster missing",
			checks:      fakeChecks{},
			substitutes: []string{"capa", "capz"},
			passing:     false,
			messages: []string{
				"wasn't found - you can trigger it by commenting on the PR with `/run app-test-suites`",
				"successful `App E2E Test Suites` Check Runs for all of `capa`, `capz` substitute it - you can trigger them by commenting on the PR with `/run app-test-suites PROVIDERS=capa,capz`",
			},
		},
		{
			name:        "vcluster missing, every substitute passed",
			checks:      fakeChecks{capa: {run(1, "success")}, capz: {run(2, "success")}},
			substitutes: []string{"capa", "capz"},
			passing:     true,
			messages:    []string{"is substituted by the successful `App E2E Test Suites` Check Runs for `capa`, `capz`"},
		},
		{
			name:        "vcluster failed, every substitute passed",
			checks:      fakeChecks{vcluster: {run(1, "failure")}, capa: {run(2, "success")}},
			substitutes: []string{"capa"},
			passing:     true,
			messages:    []string{"is substituted by"},
		},
		{
			name:        "only some substitutes passed",
			checks:      fakeChecks{capa: {run(1, "success")}, capz: {run(2, "failure")}},
			substitutes: []string{"capa", "capz"},
			passing:     false,
			messages:    []string{"wasn't found", "(passed so far: `capa`)"},
		},
		{
			name:        "a substitute still in progress",
			checks:      fakeChecks{capa: {run(1, "success")}, capz: {run(2, "")}},
			substitutes: []string{"capa", "capz"},
			passing:     false,
			messages:    []string{"(passed so far: `capa`)"},
		},
		{
			name:     "no substitutes",
			checks:   fakeChecks{capa: {run(1, "success")}},
			passing:  false,
			messages: []string{"wasn't found"},
		},
		{
			name:        "vcluster failed",
			checks:      fakeChecks{vcluster: {run(1, "failure")}},
			substitutes: []string{"capa"},
			passing:     false,
			messages:    []string{"didn't completed successfully - you can re-trigger it by commenting on the PR with `/run app-test-suites`"},
		},
		{
			name:        "rerun after a failure",
			checks:      fakeChecks{vcluster: {run(1, "failure"), run(3, "success")}},
			substitutes: []string{"capa"},
			passing:     true,
		},
		{
			name:        "failure after a success",
			checks:      fakeChecks{vcluster: {run(3, "failure"), run(1, "success")}},
			substitutes: []string{"capa"},
			passing:     false,
		},
		{
			name:        "rerun in progress",
			checks:      fakeChecks{vcluster: {run(1, "success"), run(2, "")}},
			substitutes: []string{"capa"},
			passing:     false,
			messages:    []string{"is still in progress"},
		},
		{
			name:        "substitute rerun after a failure",
			checks:      fakeChecks{capa: {run(1, "failure"), run(2, "success")}},
			substitutes: []string{"capa"},
			passing:     true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := results.New()
			checkVclusterAppTests(tc.checks, result, tc.substitutes)

			if result.ChecksPassing != tc.passing {
				t.Errorf("expected passing %t, got %t", tc.passing, result.ChecksPassing)
			}
			messages := result.GetMessages()
			for _, msg := range tc.messages {
				if !strings.Contains(messages, msg) {
					t.Errorf("expected messages to contain %q, got:\n%s", msg, messages)
				}
			}
		})
	}
}

func TestCheckPassedHints(t *testing.T) {
	t.Setenv("CONFIG_FILE", filepath.Join("..", "..", "config.yaml"))

	testCases := []struct {
		name     string
		check    string
		checkRun *gogithub.CheckRun
		passed   bool
		message  string
	}{
		{
			name:    "missing cloud check",
			check:   "App E2E Test Suites - capa",
			message: "you can trigger it by commenting on the PR with `/run app-test-suites PROVIDERS=capa`",
		},
		{
			name:    "missing vcluster check",
			check:   "App E2E Test Suites - vcluster",
			message: "you can trigger it by commenting on the PR with `/run app-test-suites`",
		},
		{
			name:     "failed cloud check",
			check:    "App E2E Test Suites - capz",
			checkRun: run(1, "failure"),
			message:  "you can re-trigger it by commenting on the PR with `/run app-test-suites PROVIDERS=capz`",
		},
		{
			name:     "passed",
			check:    "App E2E Test Suites - capa",
			checkRun: run(1, "success"),
			passed:   true,
			message:  "has completed successfully",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := results.New()
			passed := checkPassed(result, tc.check, tc.checkRun, nil)
			if passed != tc.passed {
				t.Errorf("expected passed %t, got %t", tc.passed, passed)
			}
			if !strings.Contains(result.GetMessages(), tc.message) {
				t.Errorf("expected message to contain %q, got:\n%s", tc.message, result.GetMessages())
			}
		})
	}
}
