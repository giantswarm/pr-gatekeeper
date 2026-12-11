# App E2E tests

For repos with a `tests/e2e/config.yaml` (the [apptest-framework](https://github.com/giantswarm/apptest-framework) config), Heimdall requires an `App E2E Test Suites - <provider>` check for every required provider.

The providers are read from `tests/e2e/config.yaml` and from the per-suite configs under `tests/e2e/suites/*/config.yaml`:

```yaml
# Every provider the e2e tests run on. Defaults to `capa`.
providers:
  - capa
  - capz
  - capv
# Providers that must pass to merge a development PR. Defaults to all `providers`.
requiredProviders:
  - capa
# Providers that must pass to merge a release PR. Defaults to all `providers`.
requiredProvidersOnRelease:
  - capa
  - capz
```

- The required providers are the union across all configs. A config without one of the `required*` lists (or with an empty one) requires all of its own providers.
- `/run app-test-suites` triggers only the required providers for the PR type. Run any other provider explicitly with `/run app-test-suites-single PROVIDER=<provider>`.
- A required provider that no config lists in `providers` is ignored with a warning, as no check would ever be reported for it.
- Release PRs are those opened from a `*#release#*` branch.
