# Feature Configuration

You only need two files: `features_enabled.yaml` and `features_disabled.yaml`. They decide which Cloud Manager features run in your landscape. This page is for operators who run Cloud Manager in a single-provider landscape and set these files in the Helm values of the chart.

Set each file under `manager.configFiles`. The chart mounts every key as `<key>.yaml` into the directory that `CONFIG_DIR` names:

```yaml
manager:
  configFiles:
    features_enabled:
      <key>: [<provider>, ...]
    features_disabled:
      disabledFeatures: [<key>, ...]
```

Cloud Manager reads the files once at startup. A change takes effect when the Cloud Manager pod restarts.

The release defaults are the embedded `features_enabled.yaml` shipped in the image. They apply when you supply no `features_enabled.yaml`.

## How Features Are Decided

For each feature key and runtime, Cloud Manager checks these rules in order. The first rule that applies wins.

| Order | Rule | Result |
|---|---|---|
| 1 | The runtime is on the trial plan. | Off, for every key. |
| 2 | The key is in `features_disabled.yaml`. | Off, for every provider. |
| 3 | The runtime's provider is listed for the key in an enable source. | On. |
| 4 | None of the above. | Off. |

The enable source is `features_enabled.yaml` if you supply one, otherwise the release defaults. Cloud Manager never merges the two. The release defaults contain only generally available (GA) features. SAP-operated landscapes also use `features_conditional*.yaml` files for per-shoot rules. You don't need them.

## Where the Release's Enable File Is

The release defaults are the file `pkg/feature/features_enabled.yaml` in the public repository, at the release tag. The release notes link to it:

```
https://github.com/kyma-project/cloud-manager/blob/<release-tag>/pkg/feature/features_enabled.yaml
```

## Enabling a Feature

1. Copy the release defaults.
2. Add the key and the providers, for example `nfsBackup: [aws]`. Use only keys and providers from [Feature Keys and Providers](#feature-keys-and-providers).
3. Put the content under `manager.configFiles.features_enabled`.

Supplying `features_enabled.yaml` replaces the release defaults. Everything you don't list is off, including GA features. For example, this file turns all GA features off:

```yaml
manager:
  configFiles:
    features_enabled:
      nfs: []
```

An empty file or `{}` does not do this. Cloud Manager uses the release defaults. A zero-byte file is treated as absent and logs nothing. A file with only blanks or comments logs a warning. `{}` logs an error.

## Disabling a Feature

To turn off a GA feature and keep the other defaults, list its key in `features_disabled.yaml`. You don't need a `features_enabled.yaml` for this.

```yaml
manager:
  configFiles:
    features_disabled:
      disabledFeatures: [peering]
```

The key is off for every provider and wins over `features_enabled.yaml`. To turn it off for one provider only, leave that provider out of `features_enabled.yaml`.

> [!WARNING]
> Keys are case-sensitive. Cloud Manager skips a key it doesn't know, and the feature stays on. The same happens if `features_disabled.yaml` is not valid YAML: nothing is disabled. See [Diagnosing Configuration Errors](#diagnosing-configuration-errors).

## Existing Objects When a Feature Turns Off

When a feature is off, Cloud Manager does not reconcile its resources, finalizers included. Existing objects are not updated. Objects you delete stay in `Terminating`, and the cloud resources behind them stay too.

Delete the objects of a feature before you turn it off. If you turned it off too early, enable it again and let Cloud Manager clean up.

## Feature Keys and Providers

Keys and providers are case-sensitive. Write them exactly as in the table. Cloud Manager skips an unknown key or provider and logs an error. A known provider that is not listed for a key does nothing.

| Key | Providers | On by default | Controls |
|---|---|---|---|
| `nfs` | `aws`, `gcp`, `openstack`, `alicloud` | aws, gcp | NFS volumes |
| `nfsBackup` | `aws`, `azure`, `gcp`, `openstack` | none | NFS backups, backup schedules, and restores |
| `peering` | `aws`, `azure`, `gcp` | aws, azure, gcp | VPC peering |
| `redis` | `aws`, `azure`, `gcp`, `alicloud` | aws, azure, gcp | Redis instances |
| `rediscluster` | `aws`, `azure`, `gcp`, `alicloud` | none | Redis clusters |
| `azureManagedRedis` | `azure` | none | Azure Managed Redis |
| `vpcdnslink` | `azure` | none | VPC DNS link |
| `waf` | `aws` | none | AWS WAF policies |
| `certificate` | `aws` | none | AWS certificates |
| `azureRwxPv` | `azure` | none | Cleanup of the Azure Files shares behind released volumes. Acts only where `nukeBackupsAzure` is also on for azure. |
| `exposeData` | `aws`, `azure`, `gcp`, `openstack`, `alicloud` | aws, azure, gcp, openstack | Reading the exposed data of a runtime's Scope |
| `nfs41Gcp` | `gcp` | none | NFS 4.1 for zonal and regional GCP NFS instances |
| `nukeBackupsAws` | `aws` | aws | Deleting the AWS backups left behind when a Kyma cluster is deleted |
| `nukeBackupsAzure` | `azure` | none | Deleting the Azure backups left behind when a Kyma cluster is deleted. Also on wherever nfsBackup is on for azure. |
| `nukeBackupsGcp` | `gcp` | gcp | Deleting the GCP backups left behind when a Kyma cluster is deleted |
| `vpcPeeringSync` | `aws`, `azure` | none | Peering sync handling in VPC peering |
| `runtimeSecurityAws` | `aws` | none | Runtime security for AWS runtimes |
| `runtimeSecurityAzure` | `azure` | none | Runtime security for Azure runtimes |
| `runtimeSecurityGcp` | `gcp` | none | Runtime security for GCP runtimes |

For the behavior gates, the Providers column lists the providers where the gate has an effect: `nukeBackups*` and `runtimeSecurity*` always evaluate for the provider in their name, `nfs41Gcp` is read only in GCP code, and `vpcPeeringSync` only in AWS and Azure peering code. Listing a gate for another provider is accepted but does nothing. Leave `nukeBackupsAzure` out of `features_enabled.yaml`, because `nfsBackup` already controls it. Disable it in `features_disabled.yaml` if you need it off.

## Checking After a Deploy

Cloud Manager logs the result of reading the files when it starts. Each line has an `event` field to search for. The samples below show the fields of the structured log.

1. Find `featureConfigSummary` and check that `errors` is `0`:

   ```json
   {"msg":"feature config summary","event":"featureConfigSummary","errors":0,"warnings":0}
   ```

   Fix every error before you go on.

2. Check `featureConfigSource`. It has one line per file, and `source` is `external`, `embedded` (the release defaults), `absent`, or `ignored`. `ignored` means Cloud Manager rejected the file.

3. Check the matrix, the `featureConfigMatrix` lines. There is one line per key. `cells` holds the result for each provider:

   ```json
   {"msg":"feature effective matrix","event":"featureConfigMatrix","key":"nfs","cells":"aws=disabled-by-list azure=off gcp=disabled-by-list openstack=off alicloud=off"}
   ```

   | State | Meaning |
   |---|---|
   | `on` | Enabled for this provider. |
   | `off` | Not enabled. |
   | `disabled-by-list` | Enabled in `features_enabled.yaml` but turned off by `features_disabled.yaml`. |
   | `conditional` | Enabled only where a per-shoot rule matches. You don't use these rules, so you shouldn't see it. |

   The matrix does not show the trial rule. Trial runtimes get no feature key, but the `module` feature (`CloudResources`) still runs.

4. Check that `featureConfigDrift` does not list entries you want. See [Every Upgrade](#every-upgrade).

`featureConfigUnusedKeys` lists the keys that no file names. This is information, not an error.

### Diagnosing Configuration Errors

Cloud Manager reports every problem as a `featureConfigIssue` line. It skips the smallest bad unit, and the pod always starts. The `effect` field says what happened to the feature.

A mistyped key in `features_disabled.yaml`. The feature stays on:

```json
{"level":"error","event":"featureConfigIssue","severity":"error","file":"features_disabled.yaml","path":"disabledFeatures[0]","reason":"unknown key","effect":"key Nfs NOT disabled, stays on if enabled","hint":"did you mean nfs"}
```

A mistyped provider in `features_enabled.yaml`. The provider is skipped, and the rest of the file applies:

```json
{"level":"error","event":"featureConfigIssue","severity":"error","file":"features_enabled.yaml","path":"redis[0]","reason":"unknown provider azur","effect":"provider azur skipped","hint":"did you mean azure"}
```

A mistyped key in `features_enabled.yaml` gives `"reason":"unknown key"` and `"effect":"key waf2 not enabled"`.

A file that is not valid YAML. `features_disabled.yaml` is ignored and nothing is disabled. For an invalid `features_enabled.yaml`, the effect is `file ignored, embedded GA used`, which means the release defaults apply:

```json
{"level":"error","event":"featureConfigIssue","severity":"error","file":"features_disabled.yaml","path":"line 1","reason":"yaml: line 1: did not find expected node content","effect":"file ignored, NOTHING is disabled"}
```

A file name that is close to a real one, such as `feature_enabled.yml`, is a warning and the file is ignored:

```json
{"level":"info","event":"featureConfigIssue","severity":"warning","file":"feature_enabled.yml","path":"(root)","reason":"file name is close to features_enabled.yaml but is not that file","effect":"file ignored","hint":"did you mean features_enabled.yaml"}
```

### Reading SkrStatus

The SkrStatus resource of a runtime records, for each Cloud Manager resource type, the `feature` it belongs to and the `outcomes` of the last connect.

| Outcome | Meaning |
|---|---|
| `NotSupportedByProvider` | The resource type does not exist for the runtime's cloud provider. This is normal. |
| `FeatureEnabled: true` | The feature is on. `Starting` or `Creating` follows. |
| `FeatureEnabled: false` | The feature is off for this runtime: not in `features_enabled.yaml` for its provider, in `features_disabled.yaml`, or a trial runtime. |

The features `module` (for `CloudResources`) and `prerequisite` (for `IpRange`) are not keys. `module` is always on. `prerequisite` is on except for trial runtimes.

`FeatureEnabled: false` with the feature `unknown`, or with a feature name that is not in the key table and is not `module` or `prerequisite`, is a registration defect. Cloud Manager logs it once as an error:

```json
{"level":"error","msg":"featureGateDefect","event":"featureGateDefect","kind":"Controller","subject":"*v1.PersistentVolume","feature":"unknown","reason":"unknownFeature","see":"docs/contributor/adding-a-feature.md"}
```

A defect is a bug in the release. Configuration can't fix it. Report it with the log line.

## Every Upgrade

The release defaults can change in any release. Because your `features_enabled.yaml` replaces them, a new GA feature does not turn on for you.

1. Compare the release defaults between your current and the new release tag:

   ```
   git diff <old-tag> <new-tag> -- pkg/feature/features_enabled.yaml
   ```

   You can also open `https://github.com/kyma-project/cloud-manager/compare/<old-tag>...<new-tag>` and look at that file.
2. Add the entries you want to your `features_enabled.yaml`.
3. Deploy to a non-production landscape first. Check `featureConfigSummary` and the matrix.
4. Check `featureConfigDrift`. This warning lists every `<key>/<provider>` pair that the release defaults enable and your `features_enabled.yaml` lacks. Keys in `features_disabled.yaml` are not listed. For each entry, add it to `features_enabled.yaml` or list the key in `features_disabled.yaml`:

   ```json
   {"msg":"external enable file lacks embedded entries","event":"featureConfigDrift","severity":"warning","entries":["nfs/gcp","peering/aws"],"remedy":"add to features_enabled.yaml, or list in features_disabled.yaml"}
   ```

   The summary does not count this warning.

## What Changes at This Upgrade

Before this release, an empty feature config turned on every resource type of Cloud Manager, including beta features, and trial runtimes got them too. This release turns on only the GA features, and trial runtimes get no features.

If you want to keep a feature that turns off, add it to `features_enabled.yaml` before the upgrade. Copy the release file first, because your file replaces the defaults.

These features turn off:

| Feature | Providers |
|---|---|
| `nfs` | `openstack`, `alicloud` |
| `nfsBackup` | all |
| `redis` | `alicloud` |
| `rediscluster` | all |
| `azureManagedRedis` | `azure` |
| `vpcdnslink` | `azure` |
| `waf` | `aws` |
| `certificate` | `aws` |
| `azureRwxPv` | `azure` |
| `nukeBackupsAzure` | `azure` |
| `exposeData` | `alicloud` |

These features turn on: `nukeBackupsAws` for `aws` and `nukeBackupsGcp` for `gcp`. Cloud Manager now deletes the backups that a deleted Kyma cluster leaves behind. `nfs41Gcp`, `vpcPeeringSync`, and `runtimeSecurity*` stay off.

The old `featureFlags` value is not read any more. Keep it in your values while you may still roll back to the previous chart version.

In SkrStatus, the outcome `ApiDisabled` becomes `FeatureEnabled: false`, and `CloudResources` and `IpRange` show the feature `module` and `prerequisite` instead of an empty string.
