# Feature Flags

Features decide which resources and behaviors run per provider. They do NOT control business logic. Full model: `pkg/feature/README.md`.

## Files

| File | Purpose |
|------|---------|
| `pkg/feature/features_enabled.yaml` | Embedded GA config: `key: [provider, ...]` |
| `pkg/feature/edge/features_enabled.yaml` | Edge config: every feature on. `make test` uses it |
| `pkg/feature/types/types.go` | `FeatureName` constants (the keys) and context `Key` constants |
| `pkg/feature/registry.go` | `registry` (CRD features) and `behaviorGates` (behavior gates) |

## Two Kinds of Feature

- **CRD feature** (`nfs`, `redis`, ...): the SKR looper gates the controller, indexers and manifests. A CRD type returns its feature from `SpecificToFeature()` and providers from `SpecificToProviders()`. A core-type controller calls `WithFeature(name, providers...)` on its registry builder. The reconciler needs no check of its own.
- **Behavior gate** (`exposeData`, `nukeBackupsAws`, ...): code branches on it inside a pipeline. It starts and stops nothing.

Adding either: follow `docs/contributor/adding-a-feature.md`.

## Context

Context is built from the resource type, Scope, and labels. Put the loader first in the action pipeline:

```go
feature.LoadFeatureContextFromObj(&cloudresourcesv1beta1.GcpRedisCluster{}),
```

Without a provider in the context a `newGate` gate is off and logs `featureConfigMissingProvider`. A `newProviderGate` gate supplies its own provider.

## Using a Behavior Gate

```go
// as a predicate
composed.If(feature.FFNukeBackupsAzure.Predicate(), ...)

// as a value
if feature.ExposeData.Value(ctx) { ... }
```

For a conditional on the feature of an object, for example in a shared pipeline, use `feature.FeatureForObjectEnabledPredicate(&cloudresourcesv1beta1.WafPolicy{})`.

## Defining a New Behavior Gate

1. Add `pkg/feature/ff<Name>.go`: `var <Name> = newGate("<key>", "<title>", "<description>")`, or `newProviderGate` for a gate of one provider. The description is the key's Controls text in `docs/operator/feature-configuration.md`. Name it without the `FF` prefix; the `FFNukeBackups*` names are legacy.
2. Add the gate to `behaviorGates` in `pkg/feature/registry.go`.
3. List the key with all providers in `pkg/feature/edge/features_enabled.yaml`.
4. Add a row to the key table in `docs/operator/feature-configuration.md`. `hack/check-feature-docs.sh` checks it against the edge file.
5. Run `make test-ff`. It validates the embedded and edge configs with the engine. Use `FEATURE_VALIDATE_DIR=<dir>` for another directory.

New features are not in the embedded GA file until they graduate: `docs/contributor/graduating-feature-to-ga.md`.

## Tests

- `make test` runs the edge config and fails a test that skips for a disabled feature.
- `make test-ga` runs the embedded GA config. A controller test must call `testinfra.SkipIfFeatureDisabled(&Kind{})` in `BeforeEach`, or it times out here.

## Rules

- New features are off by default: leave them out of the embedded file
- Run `make test-ff` after every features YAML edit
- Never hardcode landscape/provider in code
- A behavior gate may switch logic during gradual rollout, but the old code path and the gate MUST be removed after full rollout. Gates are not permanent configuration switches.
