# Feature flags cutover

Runbook for moving a landscape from the old `featureFlags` block (go-feature-flag, `apiDisabled` rules) to the four `features_*` files. Audience: whoever writes and reviews the landscape config PRs.

The config repo carries both the old `featureFlags` key and the new `manager.configFiles.features_*` keys. The chart version decides which engine runs. The chart already mounts every `configFiles.<key>` as `<key>.yaml`, so no chart template change is needed. The old binary ignores the new files. The new binary ignores `featureFlags` and logs one `featureConfigIssue` with `severity=info` for it.

The goal: every landscape gives the same enable/disable results before and after the switch, except for the changes in item 4.

## Precondition 0: config before chart

Merge the config PRs in order dev, stage, prod, and only then bump the chart. A new binary without its files runs on the embedded GA config and turns off every non-GA feature the landscape has today.

## 1. Map the old rules to the new files

| Old rule | New |
|---|---|
| `Disable X` on a GA feature | Leave X out of `features_enabled`. |
| `Disable all on trial` | Drop it. Trial is built into the engine and has no config counterpart. |
| Enable X for named shoots | `features_conditional`, one rule per provider. A shoot belongs to exactly one provider. |
| `provider != "azure"` | Expand to the shoot's actual provider. |
| Rule on a subaccount (stage) | Convert to the shoots behind that subaccount. |
| `defaultRule: enabled`, or a code default of `true` | List the key in `features_enabled` (below). |
| `Enable all for Phoenix`, Phoenix `nfs41Gcp` | `features_conditional_loose`. |

What to list in `features_enabled` for an enabled default:

- A CRD feature: every provider where it has a CRD, minus the providers the landscape's rules disable.
- A provider-named behavior gate (`nukeBackupsAws`, `runtimeSecurityAzure`, ...): its own provider.
- `nfs41Gcp`: `gcp`.
- `vpcPeeringSync`: `aws`, `azure`.
- `exposeData`: all five providers.
- `nukeBackupsAzure`: leave it out. It is derived from `nfsBackup` on azure.

Omit empty files from `values.yaml`.

Worked example, dev. Checked cell by cell against the old dev results; all non-trial cells match.

```yaml
features_enabled:
  nfs: [aws, gcp, openstack, alicloud]
  nfsBackup: [aws, azure, gcp, openstack]
  peering: [aws, azure, gcp]
  redis: [aws, azure, gcp]
  rediscluster: [aws, azure, gcp]
  azureManagedRedis: [azure]
  vpcdnslink: [azure]
  waf: [aws]
  certificate: [aws]
  azureRwxPv: [azure]
  exposeData: [aws, azure, gcp, openstack, alicloud]
  nfs41Gcp: [gcp]
  vpcPeeringSync: [aws, azure]
  nukeBackupsAws: [aws]
  nukeBackupsGcp: [gcp]
  runtimeSecurityAzure: [azure]
```

Dev keeps everything it has today on non-trial runtimes, including alicloud nfs and `exposeData` on alicloud. Trial changes per item 4.

### Strict file: `features_conditional`

Routine per-shoot enablement. `provider` is required, `shoots` needs at least one entry, no other fields are allowed. A rule that breaks this is skipped with an error.

```yaml
waf:
  - title: <reason or ticket>
    provider: aws
    shoots: [<shoot-name>]
```

### Loose file: `features_conditional_loose`

Sporadic exceptions only. A rule matches when every attribute it names matches the context (`landscape`, `provider`, `brokerPlan`, `globalAccount`, `subAccount`, `kyma`, `shoot`, `region`, ...). `key: '*'` enables every CRD feature, never a behavior gate; name behavior gates explicitly. A `'*'` rule needs an attribute other than `landscape`, `plane` or `feature`.

The chart renders the file with `toYaml`, which drops comments, so the warning lives above the key in `values.yaml`. The engine also logs `featureConfigLooseRules` (a warning) whenever the file has rules.

```yaml
# WARNING: loose rules are for sporadic exceptions. To enable a feature for specific
# shoots, use features_conditional (the strict file) instead.
features_conditional_loose:
  api:
    - title: Enable all for Phoenix
      key: '*'
      globalAccount: <phoenix global account id>
    - title: nfs41Gcp for Phoenix
      key: nfs41Gcp
      globalAccount: <phoenix global account id>
```

An attribute name the context never carries logs `featureConfigUnknownAttribute`, because such a rule cannot match.

An attribute the context of a call site never carries logs `featureConfigRuleAttributeAbsent` at runtime, and the rule cannot match there.

## 2. Keys absent from the old block

A key missing from the old block used its code default. Under the new engine it must be listed in the landscape's `features_enabled` if you want it on.

- `exposeData`: absent everywhere, code default on. List it.
- `nukeBackupsAzure`: absent everywhere, code default off. Leave it out; it is on for azure wherever `nfsBackup` is on for azure, unless `features_disabled.yaml` lists `nukeBackupsAzure`.
- `nukeBackupsAws`, `nukeBackupsGcp`: present in all three landscapes. Map to `[aws]` and `[gcp]`.
- `alicloud`: dropped. A leftover entry is skipped with an error.
- `azureRwxPv`: new. Dev lists `[azure]` to match today. Stage and prod get it for Phoenix through the loose `'*'` rule.

## 3. Stale keys

`gcpIpRangeV3`, `gcpNfsInstanceV2`, `gcpBackupV2`, `gcpNfsRestoreV2` and `backupScheduleV2` have no code reader. Do not carry them over; they would only log unknown-key errors.

Nothing reads `manager.useFFConfig` either. Remove it together with `featureFlags`, after prod.

## 4. Intentional behavior changes

- Every trial runtime, in every landscape, loses the behavior gates that ignore trial today: `exposeData`, `nukeBackupsAws`, `nukeBackupsGcp`, and in dev also `nfs41Gcp`, `vpcPeeringSync`, `runtimeSecurityAzure`. Trial runtimes cannot create backups (`nfsBackup` is off on trial), so no backups leak.
- Phoenix trial runtimes get nothing. Trial now wins; today `Enable all for Phoenix` is evaluated before `Disable all on trial`. That covers CRD features and every cleanup path: backup nuke on all providers, WAF and Certificate nuke, `azureRwxPv`.
- Landscapes on embedded GA lose alicloud nfs and `exposeData` on alicloud. Today only dev has alicloud runtimes, and dev keeps them (item 1).
- Restricted markets get GA only, and gain `nukeBackupsAws` and `nukeBackupsGcp`.
- SkrStatus: the outcome `ApiDisabled` becomes `FeatureEnabled: false`. `CloudResources` and `IpRange` show the feature `module` and `prerequisite` instead of an empty string.

## 5. `values.yaml` layout

`featureFlags` and the four `features_*` keys sit side by side. Roll out dev, stage, prod. Remove `featureFlags` only after the new chart is on prod.

```yaml
manager:
  configFiles:
    featureFlags:
      # old rules, unchanged until prod is verified
    features_enabled:
      nfs: [aws, gcp]
    features_conditional:
      waf:
        - title: <reason>
          provider: aws
          shoots: [<shoot-name>]
    # WARNING: loose rules are for sporadic exceptions. To enable a feature for specific
    # shoots, use features_conditional (the strict file) instead.
    features_conditional_loose:
      api:
        - title: <reason>
          key: '*'
          globalAccount: <id>
    features_disabled:
      disabledFeatures: [<key>]
```

Skip the files a landscape does not need.

## 6. Review checklist

For each landscape PR:

- Every old enable rule, `defaultRule: enabled` and code default of `true` has a new entry, for CRD features and behavior gates.
- Every GA key and provider in `pkg/feature/features_enabled.yaml` is in the landscape's `features_enabled`. Otherwise the new binary logs `featureConfigDrift`.
- No unknown keys.
- Strict rules have a provider and shoots.

## 7. Pre-cutover inventory

Run per landscape against KCP and record the result in the config PR, so every loss is known.

- Alicloud: `Scope`s with `spec.provider: alicloud`, and whether their SKRs have `AlicloudNfsVolume` objects.
- Phoenix trial: `Scope`s with the Phoenix global account label and broker plan `trial`, and any backups, WAF, certificates or Azure file shares they created. After the cutover no cleanup runs for them on deprovisioning; clean them up by hand.
- `azureRwxPv` (Azure RWX backup cleanup). Today dev acts on every Azure SKR; stage and prod act only for the Phoenix global account. No customer has it: every customer `nfsBackup` rule in stage and prod is `provider != "azure"`. Re-check before cutover in case rules changed.

## 8. Post-deploy verification

After the chart bump on a landscape, read the Cloud Manager startup log. Attach these to the config PR:

- `featureConfigSummary`: `errors=0`. `warnings` are listed with their cause.
- One `featureConfigMatrix` line per key: `key` and `cells` (for example `aws=on azure=off gcp=on openstack=off alicloud=off`). Compare it with the old results for the landscape; the only differences are the ones from item 4.
- `featureConfigSource`: `source=external` for each file you supplied, `absent` for the others. `ignored` means the file was invalid.

If `errors` is not 0, find the `featureConfigIssue` lines. Each has `severity`, `file`, `path`, `reason`, `effect` and `hint`. No `featureConfigDrift` line should be present.

Gate stage on dev showing `errors=0`, and prod on stage.

## 9. Rollback

Revert the chart. The old binary reads `featureFlags`, which stays until after prod, and ignores the new files. Rollback stops working once `featureFlags` is removed, so remove it only after prod is stable.
