# Feature engine

The engine decides which Cloud Manager features run. It reads four config files once, at startup, from a config directory. [`Initialize()`](./init.go) builds it; `cmd/main.go` calls it.

Operators: see [Feature Configuration](../../docs/operator/feature-configuration.md). Contributors: [Adding a feature](../../docs/contributor/adding-a-feature.md), [Graduating a feature to GA](../../docs/contributor/graduating-feature-to-ga.md), [Feature flags cutover](../../docs/operator/feature-flags-cutover.md).

## Files

| File | Content |
|---|---|
| `features_enabled.yaml` | `key: [provider, ...]`. Where a feature is on. |
| `features_disabled.yaml` | `disabledFeatures: [key, ...]`. Keys that are off everywhere. |
| `features_conditional.yaml` | Per-shoot enable rules, one provider per rule. |
| `features_conditional_loose.yaml` | Enable rules on any evaluation context key. |

The embedded [`features_enabled.yaml`](./features_enabled.yaml) is the GA config. It is used when no directory supplies one. A supplied `features_enabled.yaml` replaces it; the two are never merged. [`edge/features_enabled.yaml`](./edge/features_enabled.yaml) enables every feature and is what `make test` and the edge e2e runs use.

Until `Initialize` runs, the engine is the release defaults (set in the package `init()`). Only one call to `Initialize` or `InitializeFromDir` succeeds per process; any later call returns an error.

Keys and providers are case-sensitive. A bad entry is skipped and logged as `featureConfigIssue`; the process still starts.

## Features and gates

A feature key is the value of a `types.FeatureName` constant in [`types/types.go`](./types/types.go). It is one of:

- A CRD feature (`nfs`, `redis`, `peering`, ...) in the `registry` of [`registry.go`](./registry.go). The SKR looper gates every controller, indexer and installer manifest of it. A CRD type names its feature with `SpecificToFeature()`; a core-type controller declares it with `WithFeature(name, providers...)`.
- A behavior gate (`exposeData`, `nukeBackupsAws`, ...) in `behaviorGates`. Code reads it as `feature.<Gate>.Value(ctx)` or `.Predicate()` inside a pipeline. It does not start or stop a controller.

Two names are not keys. `module` is always on. `prerequisite` is on unless the runtime is on the trial plan. A feature name that is `unknown` or not in the registry is off and is a registration defect.

## Precedence

For a key and a provider, the first rule that applies wins:

1. The broker plan is `trial`: off.
2. The key is in `features_disabled.yaml`: off.
3. The provider is listed for the key in an enable source (`features_enabled.yaml`, or a matching conditional rule): on.
4. Otherwise: off.

Evaluating without a provider in the context is off, and logs `featureConfigMissingProvider` once per key and caller.

## Evaluation context

Context keys are `Key` constants in [`types/types.go`](./types/types.go).

| Key | Description |
|---|---|
| landscape | dev, stage, or prod. Always defined. |
| feature | General feature name. |
| plane | kcp or skr. |
| provider | Cloud provider as in the Shoot resource (aws, gcp, azure, openstack, alicloud). |
| brokerPlan | The KEB broker plan name, as in the KCP Kyma. |
| globalAccount | The BTP global account of the SKR. SKR features only. |
| subAccount | The BTP subaccount of the SKR. SKR features only. |
| kyma | The KCP Kyma name of the SKR. SKR features only. |
| shoot | The Shoot name of the SKR. SKR features only. |
| region | The region of the SKR as in the Shoot. |
| objKindGroup | `lower([kind].[group])`. Only for features of a specific object kind. |
| crdKindGroup | `lower([kind].[group])` of a handled CRD. |
| busolaKindGroup | `lower([kind].[group])` of a handled Busola extension ConfigMap. |
| allKindGroups | `[objKindGroup],[crdKindGroup],[busolaKindGroup]`; some may be empty. |

The context lives in the Go context. Build it with the [`ContextBuilder`](./context.go), or add it in a reconciler with `feature.LoadFeatureContextFromObj(obj)` as the first action.

## Config directory

The engine reads the first of: `FEATURE_CONFIG_DIR`, `CONFIG_DIR`, `./config/config`. A missing explicit directory is logged as an error and the embedded config is used. A missing default directory is not an error.

## Local runs

| Command | Config |
|---|---|
| `make test` | Edge: `FEATURE_CONFIG_DIR=pkg/feature/edge`. Also sets `FEATURE_SKIP_FORBIDDEN`, so a test that skips for a disabled feature fails instead. |
| `make test-ga` | The embedded GA config. |
| `make test-ff` | Validates the embedded and edge configs. |
| `make test-ff FEATURE_VALIDATE_DIR=<dir>` | Also validates `<dir>`. Prints every issue and the effective matrix. |

A controller test that passes on `make test` and times out on `make test-ga` lacks `SkipIfFeatureDisabled`. See [Adding a feature](../../docs/contributor/adding-a-feature.md).

## featurectl

`featurectl matrix` prints the configured feature matrix of a feature config as JSON, for the feature matrix dashboard. It builds a private engine from [`BuildMatrixReport`](./report.go); it does not touch the running engine.

Give exactly one input:

```
go run ./cmd/featurectl matrix --config-dir <dir>
go run ./cmd/featurectl matrix --values-file <helm values>
```

`--values-file` reads `manager.configFiles`: every key becomes `<key>.yaml` and reaches the engine, except the legacy `featureFlags` key, which is dropped silently. A `featureFlags.yaml` file in a config dir gives a warning instead. Near-miss keys such as a misspelled `features_*` reach the engine, so both inputs report them the same way. An unrelated key such as `cloudmanager` gets no issue. YAML aliases and merge keys (`<<`) are resolved by these rules: the last of duplicate own keys wins, the first source wins across `<<: [a, b]`, and own keys win over merged ones. Alias and merge expansion is capped at a work budget of 100,000 visited nodes and entries and at 256 levels of nesting; the cap does not limit the file size. An empty flag value counts as not given.

An existing directory with no `features_*` files is not an error: the report shows the embedded GA config and every file state is `absent`.

### Output

| Field | Content |
|---|---|
| `schemaVersion` | Report schema version, `1`. |
| `providers` | Every known provider, the columns of the matrix. |
| `files` | State of each `features_*` file: `loaded`, `blank`, `absent`, or `ignored`. |
| `features[]` | One entry per key: `key`, `kind` (`crd` or `gate`), `title`, `description`, `providers`, `gaProviders`, `cells`, and `rules` when a cell is conditional. |
| `issues[]` | Config problems; an empty list when there are none. |

- `features[].providers` are the providers the edge config lists for the key, plus any provider whose cell is not `off` (`on`, `conditional` or `disabled-by-list`). `cells` has an entry for each of them and maps it to `on`, `off`, `conditional`, or `disabled-by-list`. The top-level `providers` is every known provider. `gaProviders` are the known providers the embedded GA config lists for the key.
- `features[].rules` maps a provider with a conditional cell to the rules that can turn it on. A rule has `type` (`strict` or `loose`) and `title`. A strict rule adds `provider` and `shoots`; a loose rule adds `key` and `attributes`.
- `issues[]` have `severity` (`error` or `warning`), `file`, `path`, `reason`, `effect`, and optionally `hint`.
- `reason` on an issue is the cause of the problem.

Known limit: cells come from each key's own config only. A gate that is also on where another key is on is not folded in. `nukeBackupsAzure` is on where `nfsBackup` is on for azure, and its cells do not show that; its description says so. `azureRwxPv` acts only where `nukeBackupsAzure` is on, and its cells do not show that either.

Every string is untrusted text; escape it before rendering.

```
go run ./cmd/featurectl matrix --config-dir pkg/feature/edge | jq -r '.features[] | select(.cells.aws == "on") | .key'
```

### Exit codes

| Code | Meaning |
|---|---|
| 0 | The report was printed. Config issues are in `issues`, not in the exit code. |
| 1 | The input is unusable: a missing or unreadable path, a path that is not a directory, or a values file that is unparsable or whose `manager` or `manager.configFiles` is not a map. |
| 2 | Usage error: unknown command or flag, or not exactly one of `--config-dir` and `--values-file`. |

### Schema version

Additive changes keep `schemaVersion` at 1. Removing or renaming a field bumps it.

### New keys

A new feature key needs a `title` and a `description`, or the registry test fails. The description is the Controls text of the key in [Feature Configuration](../../docs/operator/feature-configuration.md).

## Running e2e

The e2e workflows take the input `feature_config`: `edge` (default) or `ga`. `edge` uses `pkg/feature/edge`. `ga` sets no directory, so Cloud Manager runs on the embedded GA config. Scheduled runs use `edge`.

The scripts in `tools/e2e` take the environment variable `E2E_FEATURE_CONFIG=edge|ga`, default `edge`:

```
E2E_FEATURE_CONFIG=ga ./tools/e2e/e2e-run-locally-os.sh
```

## Migrating local scripts

The old single-file variable is not read any more. Cloud Manager logs a `featureConfigLegacyFile` warning when it is set. Point `FEATURE_CONFIG_DIR` at a directory instead, for example:

```
export FEATURE_CONFIG_DIR=$PWD/pkg/feature/edge
```

For the old settings and how they map to the files, see [Feature flags cutover](../../docs/operator/feature-flags-cutover.md).
