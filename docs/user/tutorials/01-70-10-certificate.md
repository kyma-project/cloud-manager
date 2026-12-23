# Using Certificate Custom Resources

The Cloud Manager module offers a Certificate CustomResourceDefinition (CRD). When you apply a Certificate custom resource (CR), it imports your SSL/TLS certificate from a Kubernetes Secret into the cloud provider's certificate management service, making it available for use with cloud services.

Currently, only AWS is supported: certificates are imported into AWS Certificate Manager (ACM).

## Prerequisites  <!-- {docsify-ignore} -->

* You have the Cloud Manager module added.
* You have a valid SSL/TLS certificate and private key in PEM format.
* Optionally, you have a certificate chain (intermediate certificates) for establishing a complete chain of trust.

## Steps  <!-- {docsify-ignore} -->

### Minimal Setup

To import a basic certificate without a certificate chain, follow these steps:

1. Create a Kubernetes Secret with your certificate data.

   > [!NOTE]
   > Replace `./certificate.crt` and `./private.key` with the paths to your actual certificate and private key files.

   ```bash
   kubectl create secret tls my-tls-secret \
     --cert=./certificate.crt \
     --key=./private.key
   ```

2. Create a Certificate CR that references the Secret.

   > [!NOTE]
   > The import operation typically completes within 1-2 minutes.

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: cloud-resources.kyma-project.io/v1beta1
   kind: Certificate
   metadata:
     name: my-certificate
   spec:
     secretRef:
       name: my-tls-secret
       namespace: default
   EOF
   ```

3. Wait for the Certificate to reach the `Ready` state.

   ```bash
   kubectl wait --for=condition=Ready certificate/my-certificate --timeout=5m
   ```

4. Verify that the certificate was imported successfully.

   ```bash
   kubectl get certificate my-certificate
   ```

   Expected output:

   ```console
   NAME             STATE   PROVIDERID                                                                       AGE
   my-certificate   Ready   arn:aws:acm:us-east-1:123456789012:certificate/abc123def-4567-890a-...           5m
   ```

   The provider ID shown in the output can now be used to configure AWS services such as Application Load Balancers.

### Advanced Setup with Certificate Chain

To import a certificate with a complete certificate chain (including intermediate certificates), follow these steps:

1. Create a Kubernetes Secret with your certificate, private key, and certificate chain.

   > [!NOTE]
   > The certificate chain file should contain all intermediate and root certificates concatenated in PEM format.

   ```bash
   kubectl create secret generic my-tls-secret-with-chain \
     --from-file=tls.crt=./certificate.crt \
     --from-file=tls.key=./private.key \
     --from-file=ca.crt=./ca-bundle.crt
   ```

2. Create a Certificate CR that references the Secret.

   > [!NOTE]
   > The import operation typically completes within 1-2 minutes.

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: cloud-resources.kyma-project.io/v1beta1
   kind: Certificate
   metadata:
     name: my-certificate-with-chain
   spec:
     secretRef:
       name: my-tls-secret-with-chain
       namespace: default
   EOF
   ```

3. Wait for the Certificate to reach the `Ready` state.

   ```bash
   kubectl wait --for=condition=Ready certificate/my-certificate-with-chain --timeout=5m
   ```

4. Inspect the certificate details.

   ```bash
   kubectl get certificate my-certificate-with-chain -o yaml
   ```

   The status section shows the provider ID and conditions:

   ```yaml
   status:
     providerId: arn:aws:acm:us-east-1:123456789012:certificate/abc123def-4567-890a-bcde-123456789012
     conditions:
     - type: Ready
       status: "True"
       reason: Ready
       message: Ready
   ```

### Renewing a Certificate

To renew your certificate, follow these steps:

1. Update the Secret with the new certificate data.

   ```bash
   kubectl create secret tls my-tls-secret \
     --cert=./new-certificate.crt \
     --key=./new-private.key \
     --dry-run=client -o yaml | kubectl apply -f -
   ```

2. Cloud Manager detects the Secret change and automatically reimports the certificate.

   > [!NOTE]
   > The reimport operation typically completes within 1-2 minutes. The provider ID remains the same.

3. Verify that the certificate was updated.

   ```bash
   kubectl get certificate my-certificate -o yaml
   ```

### Deleting a Certificate

To remove a certificate from the cloud provider's certificate service, follow these steps:

1. Delete the Certificate CR.

   ```bash
   kubectl delete certificate my-certificate
   ```

   > [!NOTE]
   > If the certificate is still in use by cloud resources (such as a load balancer), the deletion is blocked. You must first remove the certificate from all cloud resources before the Certificate can be deleted.

2. Optionally, delete the Secret if it's no longer needed.

   ```bash
   kubectl delete secret my-tls-secret
   ```
