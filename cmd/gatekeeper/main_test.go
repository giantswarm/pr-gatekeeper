package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/go-github/v94/github"
)

const (
	capa          = "capa"
	capz          = "capz"
	member        = "MEMBER"
	alice         = "alice"
	skipPatchBump = "/skip-ci patch bump"
)

func TestGetAppTestProviders(t *testing.T) {
	testCases := []struct {
		name            string
		configs         []string
		isRelease       bool
		expected        []string
		expectedUnknown []string
	}{
		{
			name:     "providers from the top level config",
			configs:  []string{"appName: hello-world\nproviders:\n- capa\n- capz\n"},
			expected: []string{capa, capz},
		},
		{
			name:     "a config without providers falls back to the default provider",
			configs:  []string{"appName: hello-world\n"},
			expected: []string{capa},
		},
		{
			name: "providers only declared in a suite config are included",
			configs: []string{
				"appName: hello-world\nproviders:\n- capa\n",
				"appName: hello-world\nproviders:\n- capz\n",
			},
			expected: []string{capa, capz},
		},
		{
			name: "providers are lowercased and de-duplicated",
			configs: []string{
				"appName: hello-world\nproviders:\n- capa\n- CAPZ\n",
				"appName: hello-world\nproviders:\n- capz\n- vsphere\n",
			},
			expected: []string{capa, capz, "vsphere"},
		},
		{
			name:     "requiredProviders narrows a development PR",
			configs:  []string{"providers:\n- capa\n- capz\n- capv\nrequiredProviders:\n- capa\nrequiredProvidersOnRelease:\n- capa\n- capz\n"},
			expected: []string{capa},
		},
		{
			name:      "requiredProvidersOnRelease narrows a release PR",
			configs:   []string{"providers:\n- capa\n- capz\n- capv\nrequiredProviders:\n- capa\nrequiredProvidersOnRelease:\n- capa\n- capz\n"},
			isRelease: true,
			expected:  []string{capa, capz},
		},
		{
			name:      "a release PR requires every provider when requiredProvidersOnRelease is unset",
			configs:   []string{"providers:\n- capa\n- capz\nrequiredProviders:\n- capa\n"},
			isRelease: true,
			expected:  []string{capa, capz},
		},
		{
			name:     "an empty requiredProviders requires every provider",
			configs:  []string{"providers:\n- capa\n- capz\nrequiredProviders: []\n"},
			expected: []string{capa, capz},
		},
		{
			name: "a suite config without requiredProviders requires all of its providers",
			configs: []string{
				"providers:\n- capa\n- capz\nrequiredProviders:\n- capa\n",
				"providers:\n- capv\n",
			},
			expected: []string{capa, "capv"},
		},
		{
			name: "a required provider run by another config is not unknown",
			configs: []string{
				"providers:\n- capa\nrequiredProviders:\n- capa\n- capz\n",
				"providers:\n- capz\n",
			},
			expected: []string{capa, capz},
		},
		{
			name:            "required providers that no config runs are unknown",
			configs:         []string{"providers:\n- capa\nrequiredProviders:\n- capa\n- CAPZ\n"},
			expected:        []string{capa},
			expectedUnknown: []string{capz},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			providers, unknown, err := getAppTestProviders(tc.configs, tc.isRelease)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if !slices.Equal(providers, tc.expected) {
				t.Errorf("expected providers %v, got %v", tc.expected, providers)
			}
			if !slices.Equal(unknown, tc.expectedUnknown) && (len(unknown) != 0 || len(tc.expectedUnknown) != 0) {
				t.Errorf("expected unknown providers %v, got %v", tc.expectedUnknown, unknown)
			}
		})
	}
}

func TestGetAppTestProvidersInvalidConfig(t *testing.T) {
	_, _, err := getAppTestProviders([]string{"providers: [}"}, false)
	if err == nil {
		t.Error("expected an error for an unparsable config, got none")
	}
}

func TestFindSkipTrigger(t *testing.T) {
	lastCommit := time.Date(2026, 11, 25, 22, 58, 0, 0, time.UTC)
	before := lastCommit.Add(-time.Hour)
	after := lastCommit.Add(time.Hour)

	tests := []struct {
		name       string
		candidates []skipCandidate
		want       skipTrigger
	}{
		{
			name:       "no candidates",
			candidates: nil,
			want:       skipTrigger{},
		},
		{
			name:       "member comment with reason",
			candidates: []skipCandidate{{Body: skipPatchBump, AuthorAssociation: member, Author: alice, CreatedAt: after}},
			want:       skipTrigger{Skip: true, Reason: "patch bump", SkippedBy: alice},
		},
		{
			name:       "trigger on a later line of a review body",
			candidates: []skipCandidate{{Body: "LGTM\r\n/skip-ci patch bump\r\n", AuthorAssociation: "OWNER", Author: "bob", CreatedAt: after}},
			want:       skipTrigger{Skip: true, Reason: "patch bump", SkippedBy: "bob"},
		},
		{
			name:       "non-member is ignored",
			candidates: []skipCandidate{{Body: skipPatchBump, AuthorAssociation: "CONTRIBUTOR", Author: "eve", CreatedAt: after}},
			want:       skipTrigger{},
		},
		{
			name:       "made before the last commit",
			candidates: []skipCandidate{{Body: skipPatchBump, AuthorAssociation: member, Author: alice, CreatedAt: before}},
			want:       skipTrigger{OldSkipFound: true},
		},
		{
			name:       "missing reason",
			candidates: []skipCandidate{{Body: "/skip-ci", AuthorAssociation: member, Author: alice, CreatedAt: after}},
			want:       skipTrigger{WithoutReasonFound: true},
		},
		{
			name:       "empty approval body",
			candidates: []skipCandidate{{Body: "", AuthorAssociation: member, Author: alice, CreatedAt: after}},
			want:       skipTrigger{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := findSkipTrigger(tc.candidates, lastCommit)
			if got != tc.want {
				t.Errorf("findSkipTrigger() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

type fakeCommits struct {
	shas []string
	// files maps a commit to the files changed since, a missing one can't be compared.
	files  map[string][]string
	checks map[string]string
	err    error
}

func (f fakeCommits) GetEarlierCommits() ([]string, error) {
	return f.shas, f.err
}

func (f fakeCommits) GetFilesChangedSince(sha string) ([]string, bool, error) {
	files, ok := f.files[sha]
	return files, ok, nil
}

func (f fakeCommits) GetCheckAt(_, sha string) (*github.CheckRun, error) {
	conclusion, ok := f.checks[sha]
	if !ok {
		return nil, nil
	}
	return &github.CheckRun{Conclusion: &conclusion}, nil
}

func TestFindEarlierCheck(t *testing.T) {
	const (
		newer   = "newer"
		older   = "older"
		success = "success"
		failure = "failure"
	)
	ignored := []string{"docs/**", "CHANGELOG.md"}

	testCases := []struct {
		name               string
		commits            fakeCommits
		ignoredPaths       []string
		expectedSha        string
		expectedConclusion string
		expectErr          bool
	}{
		{
			name: "only ignored files changed since the tested commit",
			commits: fakeCommits{
				shas:   []string{newer},
				files:  map[string][]string{newer: {"CHANGELOG.md", "docs/a.md"}},
				checks: map[string]string{newer: success},
			},
			ignoredPaths:       ignored,
			expectedSha:        newer,
			expectedConclusion: success,
		},
		{
			name: "another file changed since the tested commit",
			commits: fakeCommits{
				shas:   []string{newer},
				files:  map[string][]string{newer: {"CHANGELOG.md", "main.go"}},
				checks: map[string]string{newer: success},
			},
			ignoredPaths: ignored,
		},
		{
			name: "an untested commit in between",
			commits: fakeCommits{
				shas:   []string{newer, older},
				files:  map[string][]string{newer: {"CHANGELOG.md"}, older: {"CHANGELOG.md", "docs/a.md"}},
				checks: map[string]string{older: success},
			},
			ignoredPaths:       ignored,
			expectedSha:        older,
			expectedConclusion: success,
		},
		{
			name: "the newest result counts, not an older success",
			commits: fakeCommits{
				shas:   []string{newer, older},
				files:  map[string][]string{newer: {"CHANGELOG.md"}, older: {"CHANGELOG.md"}},
				checks: map[string]string{newer: failure, older: success},
			},
			ignoredPaths:       ignored,
			expectedSha:        newer,
			expectedConclusion: failure,
		},
		{
			name: "no difference to the tested commit",
			commits: fakeCommits{
				shas:   []string{newer},
				files:  map[string][]string{newer: nil},
				checks: map[string]string{newer: success},
			},
			ignoredPaths:       ignored,
			expectedSha:        newer,
			expectedConclusion: success,
		},
		{
			name: "commits that can't be compared",
			commits: fakeCommits{
				shas:   []string{newer},
				checks: map[string]string{newer: success},
			},
			ignoredPaths: ignored,
		},
		{
			name: "no ignored paths",
			commits: fakeCommits{
				shas:   []string{newer},
				files:  map[string][]string{newer: nil},
				checks: map[string]string{newer: success},
			},
		},
		{
			name:         "commits can't be listed",
			commits:      fakeCommits{err: errors.New("failed")},
			ignoredPaths: ignored,
			expectErr:    true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			checkRun, sha, err := findEarlierCheck(tc.commits, "E2E Test Suites", tc.ignoredPaths)
			if (err != nil) != tc.expectErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if sha != tc.expectedSha || checkRun.GetConclusion() != tc.expectedConclusion {
				t.Errorf("expected '%s' from '%s', got '%s' from '%s'", tc.expectedConclusion, tc.expectedSha, checkRun.GetConclusion(), sha)
			}
		})
	}
}
