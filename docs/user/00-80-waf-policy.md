# WAF Policy

Use the Cloud Manager module to create and attach Web Application Firewall (WAF) policies to your cloud load balancers.

With the Cloud Manager module, you can provision WAF WebACLs through Kubernetes custom resources, using the cloud provider's native WAF service to protect your applications from common web threats.

## Cloud Providers

Currently, the WafPolicy feature supports Amazon Web Services and uses [AWS WAF v2](https://aws.amazon.com/waf/). This feature is only available when your Kyma cluster is running on AWS infrastructure.

You configure WAF policies using the WafPolicy custom resource (CR). For more information, see [WafPolicy Resources](./resources/README.md#waf-policy-resources).

## Prerequisites

To create WAF policies, the Cloud Manager module must be enabled in your AWS-based Kyma cluster.

## Lifecycle

WafPolicy is a cluster-scoped CR. Once you create a WafPolicy resource, Cloud Manager creates an AWS WAF WebACL and stores its ARN in the status. You can then reference the ARN in ALB Ingress annotations to attach the WebACL to a load balancer.

* WafPolicy CR
  * Holds the full WAF WebACL configuration as a JSON payload in `spec.payload`.
  * The payload is passed directly to the AWS WAF `CreateWebACL` / `UpdateWebACL` API.
  * When the payload is updated, Cloud Manager updates the WebACL in place.

* WAF Attachment
  * Cloud Manager creates the WebACL but does not attach it to load balancers directly.
  * After the WafPolicy reaches `Ready` state, copy `status.providerId` (the WebACL ARN) into the `alb.ingress.kubernetes.io/wafv2-acl-arn` annotation of your ALB Ingress.

* Status Information
  * The WafPolicy status includes the provider-specific resource identifier (`providerId`), which is the WebACL ARN on AWS.
  * State and conditions reflect the WebACL creation and update status.

## Related Information

* [Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Quickstart](./tutorials/01-70-20-waf-policy-quickstart.md)
* [Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Step-by-Step](./tutorials/01-70-30-waf-policy-step-by-step.md)
* [Cloud Manager Resources: WafPolicy](./resources/README.md#waf-policy-resources)
