# Certificate Custom Resource

The `certificate.cloud-resources.kyma-project.io` is a cluster-scoped custom resource (CR). It imports SSL/TLS certificates from Kubernetes Secrets into your cloud provider's certificate management service. Currently, only AWS is supported: certificates are imported into AWS Certificate Manager (ACM) and become available for use with AWS services such as Application Load Balancers, API Gateway, and CloudFront.

The Certificate CR references a Kubernetes Secret that must contain the certificate and private key in PEM format. Optionally, you can include a certificate chain (intermediate certificates) to establish a complete chain of trust.

When creating a Certificate, the `secretRef.name` and `secretRef.namespace` fields are mandatory. They specify the name and namespace of the Secret containing the certificate data.

## Certificate Data Requirements

The referenced Secret must contain the following keys:

* **tls.crt** (required): The X.509 certificate in PEM-encoded format
* **tls.key** (required): The private key in PEM-encoded format
* **ca.crt** (optional): The certificate chain (intermediate and root certificates) in PEM-encoded format

You can create such a Secret using the standard `kubectl create secret tls` command or by manually defining a Secret with these keys.

## Certificate Lifecycle

When you create a Certificate CR, Cloud Manager imports the certificate into the cloud provider's certificate service. The provider-specific resource identifier is stored in the CR status.

If you update the referenced Secret (for example, to renew a certificate), Cloud Manager detects the change and reimports the certificate. The `providerId` in the status remains the same if the certificate is successfully reimported.

When you delete a Certificate CR, Cloud Manager removes the certificate from the cloud provider unless it is still in use by other cloud resources (such as load balancers). In that case, the deletion is blocked until all dependencies are removed.

## Specification

This table lists the parameters of Certificate, together with their descriptions:

| Parameter               | Type   | Description                                                                                                      |
| ----------------------- | ------ | ---------------------------------------------------------------------------------------------------------------- |
| **secretRef**           | object | Required. Reference to a Secret containing certificate data.                                                     |
| **secretRef.name**      | string | Required. Name of the Secret containing `tls.crt`, `tls.key`, and optionally `ca.crt` keys.                     |
| **secretRef.namespace** | string | Required. Namespace of the Secret. The Certificate is cluster-scoped, so the namespace must be specified explicitly. |

## Status Fields

The Certificate status includes the following fields:

| Field          | Type   | Description                                                                                                           |
| -------------- | ------ | --------------------------------------------------------------------------------------------------------------------- |
| **id**         | string | Cloud Manager internal identifier for the Certificate resource.                                                       |
| **providerId** | string | Provider-specific resource identifier (for example, the AWS ACM certificate ARN).                                    |
| **conditions** | array  | Standard Kubernetes conditions array. Includes a `Ready` condition with detailed status information.                  |

> [!NOTE]
> The `STATE` column shown by `kubectl get certificate` is derived from the `Ready` condition's reason — it is not a stored status field. Possible values: `Processing`, `Ready`, `Deleting`, `Error`.

## Sample Custom Resource

### Minimal Configuration

```yaml
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: Certificate
metadata:
  name: my-app-certificate
spec:
  secretRef:
    name: my-app-tls-secret
    namespace: my-namespace
```

### Complete Example with Certificate Chain

1. Create a Secret with the certificate data:

```bash
kubectl create secret generic my-app-tls-secret \
  --namespace my-namespace\
  --from-file=tls.crt=./certificate.crt \
  --from-file=tls.key=./private.key \
  --from-file=ca.crt=./ca-bundle.crt
```

2. Create the Certificate CR:

```yaml
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: Certificate
metadata:
  name: my-app-certificate-with-chain
spec:
  secretRef:
    name: my-app-tls-secret
    namespace: my-namespace
```

3. After the certificate is imported, you can view its status:

```bash
kubectl get certificate my-app-certificate-with-chain
```

Expected output:

```console
NAME                           STATE   PROVIDERID                                                                      AGE
my-app-certificate-with-chain  Ready   arn:aws:acm:us-east-1:123456789012:certificate/abc123def-4567-890a-...          5m
```
