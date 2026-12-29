# WafPolicy Custom Resource

The `wafpolicy.cloud-resources.kyma-project.io` is a cluster-scoped custom resource (CR). It creates an AWS WAF v2 WebACL from a JSON payload and exposes the WebACL ARN in its status so it can be attached to an ALB Ingress.

The WafPolicy CR holds the full WebACL configuration in a single `spec.payload` field. The payload is passed directly to the AWS WAF `CreateWebACL` / `UpdateWebACL` API, so it must conform to the [AWS WAF v2 WebACL structure](https://docs.aws.amazon.com/waf/latest/APIReference/API_CreateWebACL.html), excluding the `Name` and `Scope` fields which are set automatically by Cloud Manager.

When creating a WafPolicy, only the `spec.payload` field is required.

## Payload Requirements

The `spec.payload` must be a valid JSON string containing the WebACL body. The following top-level fields are required:

* **DefaultAction** (required): `{"Allow": {}}` or `{"Block": {}}` — traffic disposition for requests not matched by any rule.
* **VisibilityConfig** (required): CloudWatch metrics configuration for the WebACL.
* **Rules** (required): Array of WAF rule definitions.

The `Name` and `Scope` fields must **not** be included — Cloud Manager sets them automatically.

## WAF Attachment

Cloud Manager creates and manages the WebACL but does not attach it to any load balancer. After the WafPolicy reaches the `Available` state, attach the WebACL to an ALB Ingress using the `alb.ingress.kubernetes.io/wafv2-acl-arn` annotation:

```yaml
annotations:
  alb.ingress.kubernetes.io/wafv2-acl-arn: <status.providerId>
```

## Specification

This table lists the parameters of WafPolicy, together with their descriptions:

| Parameter        | Type   | Description                                                                                                                                      |
| ---------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| **payload**      | string | Required. AWS WAF v2 WebACL configuration in JSON format. Must include `DefaultAction`, `VisibilityConfig`, and `Rules`. Do not include `Name` or `Scope`. |

## Status Fields

The WafPolicy status includes the following fields:

| Field          | Type   | Description                                                                                                           |
| -------------- | ------ | --------------------------------------------------------------------------------------------------------------------- |
| **id**         | string | Cloud Manager internal identifier for the WafPolicy resource.                                                         |
| **providerId** | string | Provider-specific resource identifier. On AWS, this is the WebACL ARN used in the ALB `wafv2-acl-arn` annotation.    |
| **conditions** | array  | Standard Kubernetes conditions array. Includes a `Ready` condition with detailed status information.                  |

> [!NOTE]
> The `STATE` column shown by `kubectl get wafpolicy` is derived from the `Ready` condition's reason — it is not a stored status field. Possible values: `Processing`, `Available`, `Deleting`, `Error`, `ConfigurationError`, `Failure`.

## Sample Custom Resource

### Minimal WafPolicy with Managed Rules

```yaml
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: WafPolicy
metadata:
  name: my-app-waf
spec:
  payload: |
    {
      "DefaultAction": { "Allow": {} },
      "Description": "WAF protection for my-app",
      "VisibilityConfig": {
        "CloudWatchMetricsEnabled": true,
        "MetricName": "my-app-waf",
        "SampledRequestsEnabled": true
      },
      "Rules": [
        {
          "Name": "known-bad-inputs",
          "Priority": 0,
          "Statement": {
            "ManagedRuleGroupStatement": {
              "VendorName": "AWS",
              "Name": "AWSManagedRulesKnownBadInputsRuleSet"
            }
          },
          "OverrideAction": { "None": {} },
          "VisibilityConfig": {
            "CloudWatchMetricsEnabled": true,
            "MetricName": "known-bad-inputs",
            "SampledRequestsEnabled": true
          }
        },
        {
          "Name": "common-rules",
          "Priority": 1,
          "Statement": {
            "ManagedRuleGroupStatement": {
              "VendorName": "AWS",
              "Name": "AWSManagedRulesCommonRuleSet"
            }
          },
          "OverrideAction": { "None": {} },
          "VisibilityConfig": {
            "CloudWatchMetricsEnabled": true,
            "MetricName": "common-rules",
            "SampledRequestsEnabled": true
          }
        }
      ]
    }
```

To view the status of the WebACL after it is created, run:

```bash
kubectl get wafpolicy my-app-waf
```

Expected output:

```console
NAME          STATE       PROVIDERID                                                                      AGE
my-app-waf    Available   arn:aws:wafv2:us-east-1:123456789012:regional/webacl/my-app-waf/...            3m
```

To retrieve the WebACL ARN for use in ALB annotations, run:

```bash
kubectl get wafpolicy my-app-waf -o jsonpath='{.status.providerId}'
# arn:aws:wafv2:us-east-1:123456789012:regional/webacl/my-app-waf/...
```
