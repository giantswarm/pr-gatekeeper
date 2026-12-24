# Heimdall - PR Gatekeeper

A PR check run that ensures requirements are met before allowing PRs to be merged.

## Features

- Configure a list of PR Checks that must all be successful before merging
- Allow skipping these checks by placing a `skip/ci` label on the PR
- Allow blocking PR merge by adding a `do-not-merge/hold` label on the PR
- Force a recheck by adding a comment to a PR containing the trigger `/recheck`
- Skip the required checks for PRs that only change ignored paths (e.g. `.github/**`, `README.md`, `CHANGELOG.md`)
- Require the App E2E tests per provider, with separate lists for development and release PRs (see [App E2E tests](docs/app-e2e-tests.md))

## How it works

1. GitHub webhooks are configured on the appropriate repo as [documented in the tekton-resources repo](https://github.com/giantswarm/tekton-resources/blob/main/README.md#repo-setup).
2. Branch protection for the main branch should be updated to require the `Heimdall - PR Gatekeeper` status check to pass before merge.
3. When updates are made to a pull request (e.g. opened, syncronized, check run completed) an event is sent to Tekton which runs the `pr-gatekeeper` app against the PR in question.
4. Upon start `pr-gatekeeper` creates a new Check Run on the PR called `Heimdall - PR Gatekeeper` in an in-progress state.
5. The repos configuration will be loaded from [`config.yaml`](./config.yaml) and will confirm that the required PR checks are in a successful state. If they are, the `Heimdall - PR Gatekeeper` PR check is update to completed successfuly. If the checks haven't completed then the `Heimdall - PR Gatekeeper` PR check remains in-progress.
6. If every file changed in the PR matches the `ignoredPaths` patterns (global, or overridden per repo) the required checks are skipped. Patterns are relative to the repo root: those ending in `/**` match a whole directory, anything else is matched against the full path (e.g. `README.md` only matches the root README). If the latest commit has no result for a required check, the result of an earlier commit of the PR counts as long as only ignored files changed since. This doesn't apply to release PRs.
7. If the PR has the `skip/ci` label then all required checks will be ignored and the PR will be allowed to be merged.
8. If the PR has the `do-not-merge/hold` label then the PR will be blocked from merging until this label is removed from the PR regardless of the other conditions being met.

## Releasing a new version

This application uses tagged releases following the standard Giant Swarm release process. To release, create a branch named `main#release#<major|minor|patch>` (or `main#release#v<x.y.z>`) and push it, which opens a release PR. Merging that PR tags the release, and CircleCI pushes a container image tagged with the release version (e.g. `gsoci.azurecr.io/giantswarm/pr-gatekeeper:0.1.0`).

The `latest` image tag is no longer used. To deploy a new release, update the image reference in the Tekton task to the released version.

## Adding Heimdall as a required PR check

Once the GitHub webhook has been configured on the repo as [documented in the tekton-resources repo](https://github.com/giantswarm/tekton-resources/blob/main/README.md#repo-setup) you can then run the below script to set Heimdall - PR Gatekeeper as a required check on PRs.

> Note: Requires `jq` to be installed and a valid `GITHUB_TOKEN` environment variable set.

```
REPO="default-apps-vsphere" # Replace with the repo name
BRANCH="main"               # Replace with the branch that has branch protection enabled

CHECKS=$(curl -L \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer ${GITHUB_TOKEN}"\
  -H "X-GitHub-Api-Version: 2022-11-28" \
  "https://api.github.com/repos/${REPO}/branches/${BRANCH}/protection/required_status_checks")

CHECKS=$(echo ${CHECKS} | jq -r '.contexts += ["Heimdall - PR Gatekeeper"] | .checks += [{"context": "Heimdall - PR Gatekeeper","app_id": 284804}]')

curl -L -X PATCH \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer ${GITHUB_TOKEN}" \
  -H "X-GitHub-Api-Version: 2022-11-28" \
  "https://api.github.com/repos/giantswarm/${REPO}/branches/${BRANCH}/protection/required_status_checks" -d "${CHECKS}"
```

## Adding (or updating) the supported labels to a repository

You will need a `GITHUB_TOKEN` environment variable set with a valid GitHub token.

```
REPO="giantswarm/cluster-aws" # Set this to the org/repo you want to add the labels too

curl --silent --fail -L -X PATCH \
  -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" -H "Authorization: Bearer ${GITHUB_TOKEN}"\
  "https://api.github.com/repos/${REPO}/labels/do-not-merge/hold" \
  -d '{"name":"do-not-merge/hold","description":"Instructs pr-gatekeeper to prevent a PR from being merged while the label is present","color":"B60205"}' || \
  curl --silent --fail -L -X POST \
    -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" -H "Authorization: Bearer ${GITHUB_TOKEN}"\
    "https://api.github.com/repos/${REPO}/labels" \
    -d '{"name":"do-not-merge/hold","description":"Instructs pr-gatekeeper to prevent a PR from being merged while the label is present","color":"B60205"}'


curl --silent --fail -L -X PATCH \
  -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" -H "Authorization: Bearer ${GITHUB_TOKEN}"\
  "https://api.github.com/repos/${REPO}/labels/skip/ci" \
  -d '{"name":"skip/ci","description":"Instructs pr-gatekeeper to ignore any required PR checks","color":"1D76DB"}' || \
  curl --silent --fail -L -X POST \
    -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" -H "Authorization: Bearer ${GITHUB_TOKEN}"\
    "https://api.github.com/repos/${REPO}/labels" \
    -d '{"name":"skip/ci","description":"Instructs pr-gatekeeper to ignore any required PR checks","color":"1D76DB"}'
```
