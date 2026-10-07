// Package providers decides which providers the app E2E tests of a repo run on,
// and which test suites run on each of them. It is the single implementation of
// that rule: the app-test-suites pipeline gets it through the `providers`
// subcommand, and Heimdall uses it to build the set of required checks.
package providers

import (
	"path"
	"slices"
	"strings"

	apptest "github.com/giantswarm/apptest-framework/v5/pkg/config"
	"k8s.io/apimachinery/pkg/util/yaml"
)

const (
	// Vcluster is the provider that runs the lightweight tests.
	Vcluster = "vcluster"
	// DefaultProvider matches the `DEFAULT_PROVIDER` default of the
	// app-test-suites pipeline, used for any apptest config that declares no
	// providers of its own.
	DefaultProvider = "capa"

	// ConfigFile is the top level apptest config. Suites without their own
	// config use it.
	ConfigFile = "tests/e2e/config.yaml"
	// SuitesDir holds one directory per test suite, each of which may carry
	// its own apptest config.
	SuitesDir = "tests/e2e/suites"

	suiteTestFileSuffix = "_suite_test.go"
	releaseBranchMarker = "#release#"
)

// Source reads files of the repo at the commit under test.
type Source interface {
	// GetFile returns the contents of the file and whether it exists.
	GetFile(path string) (string, bool, error)
	// ListFiles returns the paths of all files at any depth below dir.
	ListFiles(dir string) ([]string, error)
}

// Suite is an app E2E test suite and the parts of its apptest config that
// decide where it runs.
type Suite struct {
	Name      string
	Providers []string
	IsMCTest  bool
}

// Selection is the outcome of the selection rule.
type Selection struct {
	// Providers to run, sorted.
	Providers []string `json:"providers"`
	// Suites maps each provider to the sorted names of the suites that run
	// on it.
	Suites map[string][]string `json:"suites"`
}

// IsReleaseBranch reports whether the PR head branch belongs to a release PR,
// i.e. matches `release#*` or `*#release#*`, like every branch the
// create_release_pr workflow accepts (e.g. `main#release#v1.2.3`,
// `main#release#patch`, `release#minor`).
func IsReleaseBranch(branch string) bool {
	return strings.Contains("#"+branch, releaseBranchMarker)
}

// LoadSuites finds the test suites of the repo and their apptest config. A suite
// is a directory below SuitesDir that holds a `*_suite_test.go` file, matching
// how the pipeline finds them. It returns no suites if the repo has no
// top level apptest config, which is what opts a repo into app E2E tests.
func LoadSuites(src Source) ([]Suite, error) {
	rootContents, ok, err := src.GetFile(ConfigFile)
	if err != nil || !ok {
		return nil, err
	}
	rootConfig, err := parseConfig(rootContents)
	if err != nil {
		return nil, err
	}

	files, err := src.ListFiles(SuitesDir)
	if err != nil {
		return nil, err
	}

	names := []string{}
	for _, file := range files {
		rel := strings.TrimPrefix(file, SuitesDir+"/")
		name, rest, found := strings.Cut(rel, "/")
		if !found || name == "" || !strings.HasSuffix(path.Base(rest), suiteTestFileSuffix) {
			continue
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	suites := []Suite{}
	for _, name := range names {
		suiteConfig := rootConfig
		contents, ok, err := src.GetFile(path.Join(SuitesDir, name, "config.yaml"))
		if err != nil {
			return nil, err
		}
		if ok {
			suiteConfig, err = parseConfig(contents)
			if err != nil {
				return nil, err
			}
		}

		suites = append(suites, Suite{
			Name:      name,
			Providers: suiteConfig.Providers,
			IsMCTest:  suiteConfig.IsMCTest,
		})
	}

	return suites, nil
}

func parseConfig(contents string) (apptest.TestConfig, error) {
	config := apptest.TestConfig{}
	err := yaml.Unmarshal([]byte(contents), &config)
	return config, err
}

// Select applies the selection rule to the suites:
//   - Regular PR: suites that list vcluster run on vcluster only, the others on
//     their cloud providers.
//   - Release PR: all suites run on their cloud providers.
//   - override (if not empty): each suite runs on the given providers it lists,
//     regardless of the kind of PR.
//
// MC suites are left out of the vcluster logic: they never run on vcluster.
func Select(suites []Suite, release bool, override []string) Selection {
	override = normalize(override)

	selection := Selection{
		Providers: []string{},
		Suites:    map[string][]string{},
	}
	for _, suite := range suites {
		listed := listedProviders(suite)
		cloud := withoutVcluster(listed)

		var run []string
		switch {
		case len(override) > 0:
			for _, provider := range listed {
				if slices.Contains(override, provider) {
					run = append(run, provider)
				}
			}
		case release:
			run = cloud
		case slices.Contains(listed, Vcluster):
			run = []string{Vcluster}
		default:
			run = cloud
		}

		for _, provider := range run {
			if !slices.Contains(selection.Providers, provider) {
				selection.Providers = append(selection.Providers, provider)
			}
			selection.Suites[provider] = append(selection.Suites[provider], suite.Name)
		}
	}

	slices.Sort(selection.Providers)
	for _, names := range selection.Suites {
		slices.Sort(names)
	}

	return selection
}

// SubstituteProviders returns the cloud providers listed by the suites that
// opted into vcluster, sorted. Successful checks for all of them stand in for
// the vcluster check. It returns none if no suite opted in, or if those that
// did list no cloud provider.
func SubstituteProviders(suites []Suite) []string {
	providers := []string{}
	for _, suite := range suites {
		listed := listedProviders(suite)
		if !slices.Contains(listed, Vcluster) {
			continue
		}
		for _, provider := range withoutVcluster(listed) {
			if !slices.Contains(providers, provider) {
				providers = append(providers, provider)
			}
		}
	}
	slices.Sort(providers)

	return providers
}

// listedProviders returns the normalized providers the suite lists, falling
// back to the default provider. MC suites never list vcluster.
func listedProviders(suite Suite) []string {
	listed := normalize(suite.Providers)
	if len(listed) == 0 {
		listed = []string{DefaultProvider}
	}
	if suite.IsMCTest {
		listed = withoutVcluster(listed)
	}
	return listed
}

func withoutVcluster(providers []string) []string {
	return slices.DeleteFunc(slices.Clone(providers), func(provider string) bool {
		return provider == Vcluster
	})
}

// normalize lowercases and trims the providers, dropping empty and duplicate
// ones.
func normalize(providers []string) []string {
	normalized := []string{}
	for _, provider := range providers {
		provider = strings.ToLower(strings.TrimSpace(provider))
		if provider != "" && !slices.Contains(normalized, provider) {
			normalized = append(normalized, provider)
		}
	}
	return normalized
}

// ParseList splits a comma separated list of providers.
func ParseList(csv string) []string {
	return normalize(strings.Split(csv, ","))
}
