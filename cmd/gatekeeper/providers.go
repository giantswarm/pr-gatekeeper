package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/giantswarm/pr-gatekeeper/internal/github"
	"github.com/giantswarm/pr-gatekeeper/internal/providers"
)

const providersCommand = "providers"

// runProviders implements the `providers` subcommand. It prints, as JSON, the
// providers the app E2E tests of a PR run on and the suites that run on each
// of them. Logs go to stderr so that stdout stays parseable.
func runProviders(args []string) error {
	flags := flag.NewFlagSet(providersCommand, flag.ContinueOnError)
	repo := flags.String("repo", "", "repository name, without the owner (required)")
	pr := flags.String("pr", "", "pull request number (required)")
	override := flags.String("providers", "", "comma separated providers to run instead of the default selection, intersected with the providers each suite lists")
	output := flags.String("output", "", "also write the JSON to this file")
	err := flags.Parse(args)
	if err != nil {
		return err
	}
	if *repo == "" || *pr == "" {
		return errors.New("both --repo and --pr must be set")
	}

	gh := github.New(*repo, *pr)
	pullRequest, err := gh.GetPR()
	if err != nil {
		return fmt.Errorf("failed to fetch pull request: %w", err)
	}

	suites, err := providers.LoadSuites(&gh)
	if err != nil {
		return fmt.Errorf("failed to load app test config files: %w", err)
	}

	branch := pullRequest.GetHead().GetRef()
	release := providers.IsReleaseBranch(branch)
	selection := providers.Select(suites, release, providers.ParseList(*override))
	fmt.Fprintf(os.Stderr, "Head branch %q, release PR: %t, providers override: %q\n", branch, release, *override)

	out, err := json.Marshal(selection)
	if err != nil {
		return err
	}
	if *output != "" {
		err = os.WriteFile(*output, out, 0600)
		if err != nil {
			return err
		}
	}
	fmt.Println(string(out))

	return nil
}
