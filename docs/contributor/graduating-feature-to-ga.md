# Graduating a feature to GA

A feature is GA when it is listed in the embedded [`features_enabled.yaml`](../../pkg/feature/features_enabled.yaml). Everything else is off unless a landscape or operator enables it. Do these four steps in one change set.

1. **Add the providers to the embedded file.** In [`pkg/feature/features_enabled.yaml`](../../pkg/feature/features_enabled.yaml), add the feature key with every provider it is GA on. List only providers where the feature has a CRD. The edge config ([`pkg/feature/edge/features_enabled.yaml`](../../pkg/feature/edge/features_enabled.yaml)) already enables it everywhere it has an effect. Also update the "On by default" column of the key table in the [operator page](../operator/feature-configuration.md). For a behavior gate, list only the providers where it is GA in production; nothing on alicloud is GA.
2. **Update the golden GA table.** `goldenGA` in [`pkg/feature/golden_test.go`](../../pkg/feature/golden_test.go) is the hand-written expected GA. Edit it to match step 1. The test fails when the two disagree. Some other tests read the shipped GA directly and assert a feature's GA state. `make test` fails where one expects the graduated feature to be off on a provider you are adding; update those expectations. Today these tests are:
   - `TestFeatureSkipByNameUnderTheDefaultEngine`, `TestFeatureSkipForARealCrdUnderTheDefaultEngine` and the embedded-config case of `TestFeatureSkipByRegisteredFeatureName` in [`pkg/testinfra/featureSkip_test.go`](../../pkg/testinfra/featureSkip_test.go)
   - `TestNewFeatureGateDefaultsToTheRegistryAndTheEngine` and `TestProductionGateFollowsTheEngine` in [`pkg/skr/runtime/looper/featureGate_test.go`](../../pkg/skr/runtime/looper/featureGate_test.go)
   - `TestExportedFeatureForObjectEnabledPredicateUnderTheDefaultEngine` in [`pkg/feature/objectFeature_test.go`](../../pkg/feature/objectFeature_test.go)
   - the embedded-config rows (`redis=on nfs=on waf=off`) of `TestInitializeReadsTheResolvedDirectory` in [`pkg/feature/inittest/initdir/initdir_test.go`](../../pkg/feature/inittest/initdir/initdir_test.go)
   - the nfs and waf assertions of `TestValueWorksBeforeInitialization` in [`pkg/feature/inittest/beforeinit/beforeinit_test.go`](../../pkg/feature/inittest/beforeinit/beforeinit_test.go)
   - the waf-off assertion of `TestChild` in [`pkg/feature/inittest/oldenv/oldenv_test.go`](../../pkg/feature/inittest/oldenv/oldenv_test.go)
   - the peering assertion of `TestEngineIsConfiguredExactlyOnce` in [`pkg/feature/inittest/once/once_test.go`](../../pkg/feature/inittest/once/once_test.go)
   - the exposeData subtest in [`pkg/kcp/scope/featureContext_test.go`](../../pkg/kcp/scope/featureContext_test.go)
3. **Move prerequisite-only kinds to `prerequisite`.** A kind that exists only to serve this feature is gated by that feature. Once the feature is GA the kind must be on wherever it is, so change its `SpecificToFeature()` to `types.FeaturePrerequisite`. A `prerequisite` kind is on unless the runtime is trial and is not configurable. Example: `GcpSubnet` returns `rediscluster` today; when rediscluster is GA on gcp, `GcpSubnet` moves to `prerequisite`.
4. **Clean the landscape configs.** In each landscape's `values.yaml`, remove the feature's entries from `features_conditional` and `features_conditional_loose`, and add the feature to the landscape's external `features_enabled`. The external file replaces the embedded one, so it must list the new GA entries or the landscape loses them.

Check: `make test` and `make test-ga`. The first run uses the edge config, the second the embedded one. Review landscape PRs with the checklist in [feature-flags-cutover.md](../operator/feature-flags-cutover.md).

Restricted-market operators copy the release's embedded file. List the graduation in the release notes so they can see the change (see the operator page [feature configuration](../operator/feature-configuration.md)).
