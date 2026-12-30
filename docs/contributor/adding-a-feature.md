# Adding a feature

Every SKR object must declare the feature it belongs to and the providers it supports. The registry guard checks the registered builders and indexers, and a scheme guard test checks every type in the cloud-resources scheme. Both link here when a declaration is missing or invalid.

A controller on a core type, which cannot be feature-aware, declares its feature on the registry builder with `WithFeature(name, providers...)`. Providers are required except for `module` and `prerequisite`.

## Files to touch

Adding a CRD to an existing feature touches only the CRD type and its tests (rows 3 and 7). A CRD for a provider the feature does not list yet also needs rows 5 and 8. A new feature touches everything.

| # | File | Change |
|---|---|---|
| 1 | `pkg/feature/types/types.go` | Add the `FeatureName` constant. The key in config files is its value. |
| 2 | `pkg/feature/registry.go` | Add the feature to `registry`, with its `title` and its `description`, the Controls text of the operator key table. `TestRegistryDrift` fails when the constants and the registry differ. |
| 3 | `api/cloud-resources/v1beta1/<kind>_types.go` | Implement `SpecificToFeature()` and `SpecificToProviders()`. Return `nil` providers for all providers, otherwise only `cloudcontrolv1beta1.ProviderType` constants. |
| 4 | Setup function of a core-type controller, such as `SetupAzureRwxPvReconciler` | Call `WithFeature(name, providers...)` on the builder. Indexers cannot declare a feature, so every indexed object must be feature-aware. A type that is already feature-aware must not be declared. |
| 5 | `pkg/feature/edge/features_enabled.yaml` | List the key for every provider where it has a CRD, or for the declared providers. `make test-ff` and the `pkg/feature` edge tests fail otherwise. |
| 6 | `internal/controller/cloud-resources/declaredFeatureConfig_test.go` | For a `WithFeature` controller, call its setup function in the `declaredFeatures` helper, so its providers are checked against the edge and embedded configs. |
| 7 | Controller tests | Call `testinfra.SkipIfFeatureDisabled(&Kind{})` in the `BeforeEach`. For a `WithFeature` controller call `testinfra.SkipIfRegisteredFeatureDisabled(infra.Registry(), name)`. |
| 8 | `docs/operator/feature-configuration.md` | Add the key and providers to the key table. `hack/check-feature-docs.sh` fails unless the table equals the edge file. |

Nothing else is needed while the feature is not GA: it is off everywhere except where a landscape enables it. To make it GA, see [Graduating a feature to GA](./graduating-feature-to-ga.md).

A new behavior gate (a branch inside a pipeline, not a CRD) needs its own `ff<Name>.go`, the gate in `behaviorGates` in `pkg/feature/registry.go`, its `title` and `description` (the Controls text) and its providers in the `newGate` call when only some providers read it, a line in the edge file listing exactly the providers it acts on, and a row in the key table of `docs/operator/feature-configuration.md`. `hack/check-feature-docs.sh` fails without the row.

## Registration defects

Each defect is caught at test time by a `guard:` reason. If it reaches a running Cloud Manager, the looper refuses to start the item, logs an error with `event=featureGateDefect` and the gate defect reason in `reason`, and records the symptom in SkrStatus. A defect is a bug to fix in code, not config to change.

| Defect | `guard:` reason | Looper gate defect reason | SkrStatus symptom |
|---|---|---|---|
| CRD type has no `SpecificToFeature()` | `guard: type does not implement FeatureAwareObject` | `unknownFeature` | `FeatureEnabled: false`, feature `unknown` |
| Indexer on an object that is not feature-aware | `guard: unknownFeature: type does not implement FeatureAwareObject` | `unknownFeature` | `FeatureEnabled: false`, feature `unknown` |
| Core-type controller without `WithFeature` | `guard: unknownFeature: builder resolves to feature %q, declare an allowed feature with WithFeature or make the type feature-aware` | `unknownFeature` | `FeatureEnabled: false`, feature `unknown` |
| `SpecificToFeature()` returns `""` or a name that is not in the registry | `guard: feature %q is not allowed` | `unknownKey` | `FeatureEnabled: false`, the returned name |
| `SpecificToFeature()` returns `unknown` | `guard: feature %q is not allowed` | `unknownFeature` | `FeatureEnabled: false`, feature `unknown` |
| `WithFeature` names a feature that is not in the registry | `guard: unknownKey: feature %q is not in the registry` | `unknownKey` | `FeatureEnabled: false`, the declared name |
| `WithFeature` without providers (other than `module`, `prerequisite`) | `guard: declaredWithoutProviders: feature %q: declared feature has no providers` | `declaredWithoutProviders` | `FeatureEnabled: false`, the declared name |
| `WithFeature` or `SpecificToProviders()` names a provider that is not a `ProviderType` constant | `guard: unknownDeclaredProvider: feature %q: declared provider is not a known provider: %q` for `WithFeature`; `guard: provider %q is not a known provider` for `SpecificToProviders()` | `unknownDeclaredProvider` for `WithFeature`; none for `SpecificToProviders()` | `FeatureEnabled: false`, the declared name for `WithFeature`; `NotSupportedByProvider` for `SpecificToProviders()`, on the runner the typo was meant for |
| `WithFeature` on a type that already names its feature | `guard: declaredOnFeatureAwareObject: feature %q: feature is declared on an object that names its own feature` | `declaredOnFeatureAwareObject` | `FeatureEnabled: false`, the declared name |
| A builder declaration that is invalid in a way none of the rows above names | `guard: invalidDeclaration: feature %q: <error>` | `invalidDeclaration` | `FeatureEnabled: false`, the declared name |
| CRD type has no `SpecificToProviders()` | `guard: type does not implement ProviderAwareObject` | none (treated as all providers) | none |
| `SkipIfRegisteredFeatureDisabled` finds no builder, or more than one, declaring the feature | `guard: expected exactly one registered builder declaring feature %q, found %d` | none (test helper only) | none |

`FeatureEnabled: false` with a feature that is in the key table of the operator page, or with `prerequisite` (trial runtimes), is a switched-off feature, not a defect. The same outcome with feature `unknown`, or with any other name missing from that table, is a defect.

## Forgotten `SkipIfFeatureDisabled`

Symptom: passes locally, times out only in the GA leg. `make test` runs the edge config, which enables every feature, so the controller starts and the test passes. The GA leg uses the embedded config, where the feature is off, so the controller never starts and the test waits for a status that never comes.

Fix: call `SkipIfFeatureDisabled` (or `SkipIfRegisteredFeatureDisabled`) in the test's `BeforeEach`. Reproduce locally with `make test-ga`.

The opposite check: `make test`, which the edge CI leg runs, sets `FEATURE_SKIP_FORBIDDEN`, which turns a feature skip into a failure. A skip there means the edge file lacks the feature or one of its providers (row 5).
