package providers

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

type fakeSource map[string]string

func (f fakeSource) GetFile(path string) (string, bool, error) {
	contents, ok := f[path]
	return contents, ok, nil
}

func (f fakeSource) ListFiles(dir string) ([]string, error) {
	files := []string{}
	for path := range f {
		if strings.HasPrefix(path, dir+"/") {
			files = append(files, path)
		}
	}
	return files, nil
}

func TestSelect(t *testing.T) {
	optedIn := Suite{Name: "light", Providers: []string{"vcluster", "capa"}}
	optedInMulti := Suite{Name: "light-multi", Providers: []string{"capz", "vcluster", "capa"}}
	cloudOnly := Suite{Name: "cloud", Providers: []string{"capa", "capz"}}
	noProviders := Suite{Name: "default"}
	vclusterOnly := Suite{Name: "vcluster-only", Providers: []string{"vcluster"}}
	mc := Suite{Name: "mc", Providers: []string{"vcluster", "capa"}, IsMCTest: true}

	testCases := []struct {
		name     string
		suites   []Suite
		release  bool
		override []string
		expected Selection
	}{
		{
			name:     "regular PR, suite opted in runs on vcluster only",
			suites:   []Suite{optedIn},
			expected: Selection{Providers: []string{"vcluster"}, Suites: map[string][]string{"vcluster": {"light"}}},
		},
		{
			name:   "regular PR, suites that didn't opt in run on their cloud providers",
			suites: []Suite{cloudOnly, noProviders},
			expected: Selection{Providers: []string{"capa", "capz"}, Suites: map[string][]string{
				"capa": {"cloud", "default"},
				"capz": {"cloud"},
			}},
		},
		{
			name:   "regular PR, mixed repo",
			suites: []Suite{optedIn, cloudOnly},
			expected: Selection{Providers: []string{"capa", "capz", "vcluster"}, Suites: map[string][]string{
				"vcluster": {"light"},
				"capa":     {"cloud"},
				"capz":     {"cloud"},
			}},
		},
		{
			name:   "regular PR, MC suites are left out of the vcluster logic",
			suites: []Suite{mc, optedIn},
			expected: Selection{Providers: []string{"capa", "vcluster"}, Suites: map[string][]string{
				"vcluster": {"light"},
				"capa":     {"mc"},
			}},
		},
		{
			name:    "release PR, all suites run on their cloud providers",
			suites:  []Suite{optedInMulti, cloudOnly, noProviders, mc},
			release: true,
			expected: Selection{Providers: []string{"capa", "capz"}, Suites: map[string][]string{
				"capa": {"cloud", "default", "light-multi", "mc"},
				"capz": {"cloud", "light-multi"},
			}},
		},
		{
			name:     "release PR, a suite listing only vcluster doesn't run",
			suites:   []Suite{vclusterOnly},
			release:  true,
			expected: Selection{Providers: []string{}, Suites: map[string][]string{}},
		},
		{
			name:     "override is intersected with the providers each suite lists",
			suites:   []Suite{optedIn, cloudOnly, noProviders},
			override: []string{"capa"},
			expected: Selection{Providers: []string{"capa"}, Suites: map[string][]string{"capa": {"cloud", "default", "light"}}},
		},
		{
			name:     "override applies to release PRs too",
			suites:   []Suite{optedIn, cloudOnly},
			release:  true,
			override: []string{"vcluster"},
			expected: Selection{Providers: []string{"vcluster"}, Suites: map[string][]string{"vcluster": {"light"}}},
		},
		{
			name:     "override never runs MC suites on vcluster",
			suites:   []Suite{mc},
			override: []string{"vcluster", "capa"},
			expected: Selection{Providers: []string{"capa"}, Suites: map[string][]string{"capa": {"mc"}}},
		},
		{
			name:     "override with a provider no suite lists",
			suites:   []Suite{cloudOnly},
			override: []string{"vsphere"},
			expected: Selection{Providers: []string{}, Suites: map[string][]string{}},
		},
		{
			name:     "providers are normalized",
			suites:   []Suite{{Name: "upper", Providers: []string{" VCluster", "CAPA"}}},
			override: []string{" CAPA "},
			expected: Selection{Providers: []string{"capa"}, Suites: map[string][]string{"capa": {"upper"}}},
		},
		{
			name:     "no suites",
			expected: Selection{Providers: []string{}, Suites: map[string][]string{}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			selection := Select(tc.suites, tc.release, tc.override)
			if !reflect.DeepEqual(selection, tc.expected) {
				t.Errorf("expected %+v, got %+v", tc.expected, selection)
			}
		})
	}
}

func TestSubstituteProviders(t *testing.T) {
	testCases := []struct {
		name     string
		suites   []Suite
		expected []string
	}{
		{
			name: "cloud providers of the suites that opted in",
			suites: []Suite{
				{Name: "a", Providers: []string{"vcluster", "capa"}},
				{Name: "b", Providers: []string{"capz", "vcluster"}},
				{Name: "c", Providers: []string{"vsphere"}},
			},
			expected: []string{"capa", "capz"},
		},
		{
			name:     "no suite opted in",
			suites:   []Suite{{Name: "a", Providers: []string{"capa"}}},
			expected: []string{},
		},
		{
			name:     "suites that opted in list no cloud provider",
			suites:   []Suite{{Name: "a", Providers: []string{"vcluster"}}},
			expected: []string{},
		},
		{
			name:     "MC suites didn't opt in",
			suites:   []Suite{{Name: "a", Providers: []string{"vcluster", "capa"}, IsMCTest: true}},
			expected: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			providers := SubstituteProviders(tc.suites)
			if !slices.Equal(providers, tc.expected) {
				t.Errorf("expected %v, got %v", tc.expected, providers)
			}
		})
	}
}

func TestIsReleaseBranch(t *testing.T) {
	testCases := map[string]bool{
		"main#release#v1.2.3":           true,
		"release-v1.2.x#release#v1.2.3": true,
		"main#release#patch":            true,
		"release#minor":                 true,
		"master#release#major-rc":       true,
		"feature/release":               false,
		"release-v1.2.3":                false,
		"prerelease#minor":              false,
		"main":                          false,
	}

	for branch, expected := range testCases {
		if IsReleaseBranch(branch) != expected {
			t.Errorf("IsReleaseBranch(%q): expected %t", branch, expected)
		}
	}
}

func TestLoadSuites(t *testing.T) {
	testCases := []struct {
		name     string
		files    fakeSource
		expected []Suite
	}{
		{
			name: "no top level config",
			files: fakeSource{
				"tests/e2e/suites/basic/basic_suite_test.go": "",
				"tests/e2e/suites/basic/config.yaml":         "providers: [capa]",
			},
		},
		{
			name: "suites use their own config, or the top level one",
			files: fakeSource{
				"tests/e2e/config.yaml":                            "appName: app\nproviders: [vcluster, capa]\n",
				"tests/e2e/suites/basic/basic_suite_test.go":       "",
				"tests/e2e/suites/basic/basic_test.go":             "",
				"tests/e2e/suites/mc/mc_suite_test.go":             "",
				"tests/e2e/suites/mc/config.yaml":                  "providers: [capa]\nisMCTest: true\n",
				"tests/e2e/suites/nested/sub/nested_suite_test.go": "",
			},
			expected: []Suite{
				{Name: "basic", Providers: []string{"vcluster", "capa"}},
				{Name: "mc", Providers: []string{"capa"}, IsMCTest: true},
				{Name: "nested", Providers: []string{"vcluster", "capa"}},
			},
		},
		{
			name: "directories without a suite test file are not suites",
			files: fakeSource{
				"tests/e2e/config.yaml":                "providers: [capa]",
				"tests/e2e/suites/helpers/helpers.go":  "",
				"tests/e2e/suites/helpers/config.yaml": "providers: [capz]",
				"tests/e2e/suites/stray_suite_test.go": "",
			},
			expected: []Suite{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			suites, err := LoadSuites(tc.files)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if !reflect.DeepEqual(suites, tc.expected) {
				t.Errorf("expected %+v, got %+v", tc.expected, suites)
			}
		})
	}
}

func TestLoadSuitesInvalidConfig(t *testing.T) {
	_, err := LoadSuites(fakeSource{"tests/e2e/config.yaml": "providers: [}"})
	if err == nil {
		t.Error("expected an error for an unparsable config, got none")
	}
}

func TestParseList(t *testing.T) {
	providers := ParseList(" CAPA,,capz , capa")
	if !slices.Equal(providers, []string{"capa", "capz"}) {
		t.Errorf("unexpected providers %v", providers)
	}
}
