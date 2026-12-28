# AWS e2e identity federation (OpenTofu)

Declarative setup of the two OIDC trusts the e2e tests need in the AWS account:

- **Gardener workload identity**: shoots and cloud-manager authenticate to AWS through a Garden `CredentialsBinding` (`iam-garden.tf`, `k8s-garden.tf`)
- **GitHub Actions**: the e2e workflow authenticates to AWS to run `e2e/tf/aws-peering-target` (`iam-github.tf`)

## Gardener workload identity

The stack owns:

- IAM OIDC identity provider trusting the Gardener workload identity issuer
- shared IAM policy (`Gardener` by default), content from `resources/gardener-policy.json` (the only authority)
- IAM role (`Gardener-Workload-Identity` by default), trusted only through that provider, for the configured audience **and** for `sub` = `gardener.cloud:workloadidentity:<namespace>:<workload-identity-name>:*`
- the role/policy attachment
- Garden `WorkloadIdentity` and `CredentialsBinding` in the project namespace

It replaces the imperative `e2e/scripts/gardener-aws.sh`, which stays as a fallback. The stack is independent of it.

## GitHub Actions

The stack owns:

- IAM OIDC identity provider for `https://token.actions.githubusercontent.com`, client id `sts.amazonaws.com`
- IAM policy (`GitHub-Cloud-Manager-Peering-Target` by default), content from `resources/github-peering-target-policy.json`. It allows only the EC2 actions `e2e/tf/aws-peering-target` performs (VPC, subnet, internet gateway, route table, security group, instance, tags, `ec2:Describe*`). VPC peering is done by cloud-manager, not by this role.
- IAM role `github-com-cloud-manager-peering-target`, trusted for `aud` = `sts.amazonaws.com` **and** `sub` like `repo:<github_repository>:*` (any workflow run of `kyma-project/cloud-manager` by default), max session duration 4h by default
- the role/policy attachment

The role ARN is the output `github_peering_target_role_arn`. The workflow needs `id-token: write` and assumes the role with `aws-actions/configure-aws-credentials` (`role-to-assume`, `role-duration-seconds` up to `github_max_session_duration`), so the credentials last from the peering target apply to its destroy. See [GitHub docs](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws).

Variables: `github_repository`, `github_role_name`, `github_policy_name`, `github_max_session_duration`, see `variables.tf`.

## Requirements

- OpenTofu **>= 1.8** (early evaluation of variables in the `backend` block). HashiCorp Terraform is not supported.
- `kubectl` (used by the destroy guard)
- access to the GCS state bucket (`gcloud auth application-default login`)
- AWS credentials for the target account, taken from the environment only

## Usage

```shell
# 1. log in to AWS, credentials are read from the environment
aws sso login --profile <profile>
export AWS_PROFILE=<profile>

# 2. log in to GCP, backend state is in GCS bucket
gcloud auth application-default login

# 3. create your local vars file (gitignored), see terraform.tfvars.example
cp terraform.tfvars.example terraform.tfvars
$EDITOR terraform.tfvars

# 3. run
tofu init
tofu plan
tofu apply
```

`terraform.tfvars` is auto-loaded, also at `init` (the backend needs the bucket). Required values:

| Variable | Meaning |
|----------|---------|
| `state_gcs_bucket` | GCS bucket holding the state |
| `aws_account_id` | the only account the AWS provider will run against |
| `garden_kubeconfig_path` | Garden kubeconfig, `~` is expanded. Its **current context must set the project namespace** (not empty, not `default`) |

Everything else has a default, see `variables.tf`. The issuer is read from the `workloadIdentityIssuerURL` field in the `gardenerAPIServer` key of the `gardener-system-public/gardener-info` configmap, the namespace from the kubeconfig's current context.

All AWS resources are tagged `org=Kyma`, `team=Phoenix`, `purpose=e2e` through provider default tags.

## Adopting the script-created setup

`import` blocks adopt everything the script created. The first `tofu plan` must show the imports and **no destroy or replacement**. Expected in-place changes: tags on the policy, the added `sub` condition in the role trust policy, and possibly field ownership changes on the two Garden objects. If anything is replaced, stop and investigate. After the first successful apply the import blocks may be removed.

## Destroy

`tofu destroy` is ordered and guarded:

1. A guard runs first and **refuses to start if any shoot in the project still uses the CredentialsBinding**, naming the shoots. **Delete the shoots using the binding first.** A refused destroy leaves everything untouched.
2. Garden objects are removed before the Gardener IAM resources: CredentialsBinding, WorkloadIdentity, then role, attachment and OIDC provider.
3. Garden object deletion has a 3 minute timeout, so a deletion held by a finalizer fails instead of hanging. The delete request has then already been sent: the CredentialsBinding stays `Terminating` until its shoots are gone, and new shoots cannot use it meanwhile.
4. The GitHub resources are not covered by the guard, nothing in Garden depends on them.
5. Deleting the shared policy fails with `DeleteConflict` while it is still attached to principals outside this stack. That is expected and those attachments are deliberately not managed here.
