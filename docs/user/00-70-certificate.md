# Certificate

Use the Cloud Manager module to import SSL/TLS certificates into cloud provider certificate management services.

The Cloud Manager module allows you to import SSL/TLS certificates from Kubernetes Secrets into the certificate management service of your cloud provider, making them available for use with cloud load balancers and other services.

## Cloud Providers

Currently, the Certificate feature supports Amazon Web Services and uses [AWS Certificate Manager (ACM)](https://aws.amazon.com/certificate-manager/). This feature is only available when your Kyma cluster is running on AWS infrastructure.

You configure certificate imports using the Certificate custom resource (CR). For more information, see [Certificate Resources](./resources/README.md#certificate-resources).

## Prerequisites

To import certificates into the cloud provider's certificate management service, the Cloud Manager module must be enabled in your Kyma cluster.

The certificate data must be available in a Kubernetes Secret with the following keys:
* `tls.crt` - The certificate in PEM format (required)
* `tls.key` - The private key in PEM format (required)
* `ca.crt` - The certificate chain in PEM format (optional)

## Lifecycle

Certificate is a cluster-level CR. Once you create a Certificate resource, Cloud Manager imports the certificate referenced in the Secret into the cloud provider's certificate management service.

* Certificate CR
  * Certificate is a cluster-level CR.
  * References a Kubernetes Secret containing the certificate data.
  * The certificate is imported into the cloud provider's certificate service and kept in sync with the Secret.

* Certificate Import
  * When a Certificate CR is created, Cloud Manager reads the certificate data from the referenced Secret.
  * The certificate is imported into the cloud provider's certificate service in the region where your Kyma cluster is running.
  * The provider-specific identifier of the imported certificate is stored in the Certificate status.
  * If the Secret is updated, Cloud Manager reimports the certificate.

* Status Information
  * The Certificate status includes the provider-specific resource identifier (`providerId`).
  * Certificate state and conditions reflect the import status.

## Related Information

* [Using Certificate Custom Resources](./tutorials/01-70-10-certificate.md)
* [Cloud Manager Resources: Certificate](./resources/README.md#certificate-resources)
