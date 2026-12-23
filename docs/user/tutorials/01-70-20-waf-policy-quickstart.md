# Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Quickstart

This guide deploys two applications (`store` and `backoffice`) in a Kyma cluster and exposes them through dedicated Istio ingress gateways using the Kubernetes Gateway API, with an AWS ALB per app providing HTTPS termination, HTTP→HTTPS redirect, end-to-end TLS, and AWS WAF protection.

Both apps share a single wildcard TLS certificate and a single ACM import. Each app has its own Gateway, HTTPRoute, ALB Ingress, WafPolicy, and DNSEntry.

For a step-by-step guide with incremental checkpoints at each stage, see [Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Step-by-Step](./01-70-30-waf-policy-step-by-step.md).

## Prerequisites  <!-- {docsify-ignore} -->

* You have the Cloud Manager module added (provides `Certificate` and `WafPolicy` CRDs).
* Verify the Kyma Istio module is added. It's added by default; it installs Kubernetes Gateway API CRDs and provisions the `istio` GatewayClass.
* You have a valid domain covered by a Gardener DNSProvider. Setting it up requires two resources in the cluster: a `Secret` holding the provider credentials and a `DNSProvider` resource that references it. See Step 0 below for step-by-step instructions using GCP Cloud DNS; the same two-resource pattern applies to other providers (AWS Route 53, Azure DNS, etc.) — substitute the appropriate `type` and credential key.

## Architecture  <!-- {docsify-ignore} -->

```
Client (HTTPS)
  ↓
ALB  (internet-facing, per app)
  HTTP:80  → 301 redirect to HTTPS
  HTTPS:443 → terminates client TLS (shared ACM wildcard cert)
  WAF: per-app WebACL attached via wafv2-acl-arn annotation
  ↓
Worker Node NodePort (HTTPS)
  ↓
<app>-gateway-istio Pod  (terminates ALB→Istio TLS with shared wildcard-tls-certs)
  ↓
<app>-gateway  (Gateway, HTTPS listener with no hostname)
  ↓
HTTPRoute → <app> Service (ClusterIP) → <app> Pod (2/2 with Istio sidecar)
```

## Steps  <!-- {docsify-ignore} -->

### Set environment variables

> [!NOTE]
> Replace the domain with the actual domain of your Kyma cluster.

```bash
export DOMAIN="custom.phx.dev.kyma.ondemand.com"
export NAMESPACE="store"
echo "Domain: $DOMAIN  Namespace: $NAMESPACE"
```

### Step 0: Custom Domain Setup

Skip if a `DNSProvider` covering `${DOMAIN}` already exists in the cluster.

The steps below use GCP Cloud DNS. For other providers substitute the appropriate `type` field and credential key name.

```bash
export DNS_PROVIDER_NAME="gcp-clouddns-provider"
export DNS_PROVIDER_NAMESPACE="default"
export GCP_SA_JSON_PATH="/path/to/sa.json"
```

Create a Secret from the GCP service account JSON file:

```bash
kubectl create secret generic ${DNS_PROVIDER_NAME} \
  --namespace=${DNS_PROVIDER_NAMESPACE} \
  --from-file=serviceaccount.json=${GCP_SA_JSON_PATH}
```

> [!NOTE]
> The key name must be `serviceaccount.json` — the Gardener DNS controller for `google-clouddns` requires this exact key.

Register the DNS provider:

```bash
kubectl apply -f - <<EOF
apiVersion: dns.gardener.cloud/v1alpha1
kind: DNSProvider
metadata:
  annotations:
    dns.gardener.cloud/class: garden
  name: ${DNS_PROVIDER_NAME}
  namespace: ${DNS_PROVIDER_NAMESPACE}
spec:
  domains:
    include:
    - ${DOMAIN}
  secretRef:
    name: ${DNS_PROVIDER_NAME}
  type: google-clouddns
EOF
```

```bash
kubectl wait --for=condition=Ready dnsprovider/${DNS_PROVIDER_NAME} \
  -n ${DNS_PROVIDER_NAMESPACE} --timeout=2m
```

> [!NOTE]
> GCP cannot create CNAME records for ELB hostnames. Add `dns.gardener.cloud/resolve-targets-to-addresses: "true"` to each `DNSEntry` (Step 6) so the DNS controller writes A records instead.

### Step 1: Create namespace

```bash
kubectl apply -f - <<EOF
apiVersion: v1
kind: Namespace
metadata:
  name: ${NAMESPACE}
  labels:
    istio-injection: enabled
EOF
```

Verify:
```bash
kubectl get namespace ${NAMESPACE} --show-labels
# Expected label: istio-injection=enabled
```

### Step 2: Create shared wildcard TLS certificate

One Gardener certificate covers all subdomains and is shared by both apps.

```bash
kubectl apply -f - <<EOF
apiVersion: cert.gardener.cloud/v1alpha1
kind: Certificate
metadata:
  name: wildcard-tls-cert
  namespace: ${NAMESPACE}
spec:
  commonName: "*.${DOMAIN}"
  issuerRef:
    name: garden
  secretName: wildcard-tls-certs
EOF
```

Wait for the Certificate and its Secret:
```bash
kubectl wait --for=condition=Ready certificate.cert.gardener.cloud/wildcard-tls-cert \
  -n ${NAMESPACE} --timeout=5m
kubectl get secret wildcard-tls-certs -n ${NAMESPACE}
```

### Step 3: Import the certificate into ACM and create WAF policies

Apply all three Cloud Manager resources together — they provision in parallel.

The `Certificate` resource imports the wildcard TLS secret into AWS Certificate Manager (ACM). Each `WafPolicy` resource creates an independent AWS WAF WebACL for its app.

> [!NOTE]
> WebACL creation takes 2–3 minutes each. Wait using the commands below before proceeding.

```bash
kubectl apply -f - <<EOF
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: Certificate
metadata:
  name: wildcard-acm-cert
spec:
  secretRef:
    name: wildcard-tls-certs
    namespace: ${NAMESPACE}
---
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: WafPolicy
metadata:
  name: store-waf
spec:
  payload: |
    {
      "DefaultAction": { "Allow": {} },
      "Description": "Common threat protection for store",
      "VisibilityConfig": {
        "CloudWatchMetricsEnabled": true,
        "MetricName": "store-waf",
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
---
apiVersion: cloud-resources.kyma-project.io/v1beta1
kind: WafPolicy
metadata:
  name: backoffice-waf
spec:
  payload: |
    {
      "DefaultAction": { "Allow": {} },
      "Description": "Common threat protection for backoffice",
      "VisibilityConfig": {
        "CloudWatchMetricsEnabled": true,
        "MetricName": "backoffice-waf",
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
EOF
```

Wait for all three resources to be ready:
```bash
kubectl wait --for=condition=Ready \
  certificate.cloud-resources.kyma-project.io/wildcard-acm-cert \
  --timeout=5m

kubectl wait --for=condition=Ready wafpolicy/store-waf wafpolicy/backoffice-waf \
  --timeout=20m
```

Capture the ARNs:
```bash
export CERT_ARN=$(kubectl get certificate.cloud-resources.kyma-project.io wildcard-acm-cert \
  -o jsonpath='{.status.providerId}')
export STORE_WAF_ARN=$(kubectl get wafpolicy store-waf \
  -o jsonpath='{.status.providerId}')
export BACKOFFICE_WAF_ARN=$(kubectl get wafpolicy backoffice-waf \
  -o jsonpath='{.status.providerId}')
echo "ACM ARN:            $CERT_ARN"
echo "store WAF ARN:      $STORE_WAF_ARN"
echo "backoffice WAF ARN: $BACKOFFICE_WAF_ARN"
```

### Step 4: Deploy apps, Gateways, and HTTPRoutes

Both apps share `wildcard-tls-certs`. Each gets its own Gateway and HTTPRoute.

> [!NOTE]
> The HTTPS Gateway listener omits `hostname`. This is required for end-to-end TLS: when the ALB connects to the backend over HTTPS it does not forward the original client SNI, so the Gateway must accept any SNI. The Kubernetes Gateway API rejects a bare `*`; omitting the field entirely is the correct solution.
>
> The `aws-load-balancer-internal: "true"` annotation makes Istio provision each NLB as internal — they are intermediate hops from the ALBs and do not need to be publicly reachable.

```bash
kubectl apply -f - <<EOF
apiVersion: v1
kind: Service
metadata:
  name: store
  namespace: ${NAMESPACE}
  labels:
    app: store
spec:
  type: ClusterIP
  ports:
  - name: http
    port: 8000
    targetPort: 80
    protocol: TCP
  selector:
    app: store
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: store
  namespace: ${NAMESPACE}
  labels:
    app: store
spec:
  replicas: 1
  selector:
    matchLabels:
      app: store
  template:
    metadata:
      labels:
        app: store
    spec:
      containers:
      - name: store
        image: docker.io/kong/httpbin:latest
        imagePullPolicy: IfNotPresent
        ports:
        - containerPort: 80
          protocol: TCP
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: store-gateway
  namespace: ${NAMESPACE}
  annotations:
    service.beta.kubernetes.io/aws-load-balancer-internal: "true"
spec:
  gatewayClassName: istio
  listeners:
  - name: https
    port: 443
    protocol: HTTPS
    tls:
      mode: Terminate
      certificateRefs:
      - kind: Secret
        group: ""
        name: wildcard-tls-certs
  - name: http
    port: 80
    protocol: HTTP
    hostname: "store.${DOMAIN}"
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: store
  namespace: ${NAMESPACE}
spec:
  parentRefs:
  - name: store-gateway
    namespace: ${NAMESPACE}
  hostnames:
  - "store.${DOMAIN}"
  rules:
  - matches:
    - path:
        type: PathPrefix
        value: /
    backendRefs:
    - name: store
      port: 8000
---
apiVersion: v1
kind: Service
metadata:
  name: backoffice
  namespace: ${NAMESPACE}
  labels:
    app: backoffice
spec:
  type: ClusterIP
  ports:
  - name: http
    port: 8000
    targetPort: 80
    protocol: TCP
  selector:
    app: backoffice
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: backoffice
  namespace: ${NAMESPACE}
  labels:
    app: backoffice
spec:
  replicas: 1
  selector:
    matchLabels:
      app: backoffice
  template:
    metadata:
      labels:
        app: backoffice
    spec:
      containers:
      - name: backoffice
        image: docker.io/kong/httpbin:latest
        imagePullPolicy: IfNotPresent
        ports:
        - containerPort: 80
          protocol: TCP
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: backoffice-gateway
  namespace: ${NAMESPACE}
  annotations:
    service.beta.kubernetes.io/aws-load-balancer-internal: "true"
spec:
  gatewayClassName: istio
  listeners:
  - name: https
    port: 443
    protocol: HTTPS
    tls:
      mode: Terminate
      certificateRefs:
      - kind: Secret
        group: ""
        name: wildcard-tls-certs
  - name: http
    port: 80
    protocol: HTTP
    hostname: "backoffice.${DOMAIN}"
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: backoffice
  namespace: ${NAMESPACE}
spec:
  parentRefs:
  - name: backoffice-gateway
    namespace: ${NAMESPACE}
  hostnames:
  - "backoffice.${DOMAIN}"
  rules:
  - matches:
    - path:
        type: PathPrefix
        value: /
    backendRefs:
    - name: backoffice
      port: 8000
EOF
```

Verify Pods and gateways:
```bash
kubectl wait --for=condition=ready pod -l app=store -n ${NAMESPACE} --timeout=120s
kubectl wait --for=condition=ready pod -l app=backoffice -n ${NAMESPACE} --timeout=120s
kubectl get pods -n ${NAMESPACE}
# store-xxxxxxxxx-xxxxx         2/2     Running   ← must be 2/2
# backoffice-xxxxxxxxx-xxxxx    2/2     Running   ← must be 2/2

kubectl wait --for=condition=Programmed gateway/store-gateway gateway/backoffice-gateway \
  -n ${NAMESPACE} --timeout=3m
```

### Step 5: Create ALB Ingresses

Wait for the NLB Services provisioned by Istio to get their hostnames:
```bash
until kubectl get svc store-gateway-istio -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}' 2>/dev/null | grep -q .; do sleep 3; done
until kubectl get svc backoffice-gateway-istio -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}' 2>/dev/null | grep -q .; do sleep 3; done
echo "NLB Services ready."
```

Create both ALB Ingresses with HTTPS, ACM certificate, and WAF already attached:

> [!NOTE]
> `healthcheck-port: "15021"` — use the Service port number as a string literal. This is the Istio readiness port on the `<gateway-name>-istio` Service. Do not use the nodePort value.

```bash
kubectl apply -f - <<EOF
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: store-alb
  namespace: ${NAMESPACE}
  annotations:
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/target-type: instance
    alb.ingress.kubernetes.io/backend-protocol: HTTPS
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP":80},{"HTTPS":443}]'
    alb.ingress.kubernetes.io/ssl-redirect: '443'
    alb.ingress.kubernetes.io/certificate-arn: ${CERT_ARN}
    alb.ingress.kubernetes.io/healthcheck-path: /healthz/ready
    alb.ingress.kubernetes.io/healthcheck-port: "15021"
    alb.ingress.kubernetes.io/healthcheck-protocol: HTTP
    alb.ingress.kubernetes.io/success-codes: '200'
    alb.ingress.kubernetes.io/wafv2-acl-arn: ${STORE_WAF_ARN}
spec:
  ingressClassName: alb
  rules:
  - host: store.${DOMAIN}
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: store-gateway-istio
            port:
              number: 443
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: backoffice-alb
  namespace: ${NAMESPACE}
  annotations:
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/target-type: instance
    alb.ingress.kubernetes.io/backend-protocol: HTTPS
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP":80},{"HTTPS":443}]'
    alb.ingress.kubernetes.io/ssl-redirect: '443'
    alb.ingress.kubernetes.io/certificate-arn: ${CERT_ARN}
    alb.ingress.kubernetes.io/healthcheck-path: /healthz/ready
    alb.ingress.kubernetes.io/healthcheck-port: "15021"
    alb.ingress.kubernetes.io/healthcheck-protocol: HTTP
    alb.ingress.kubernetes.io/success-codes: '200'
    alb.ingress.kubernetes.io/wafv2-acl-arn: ${BACKOFFICE_WAF_ARN}
spec:
  ingressClassName: alb
  rules:
  - host: backoffice.${DOMAIN}
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: backoffice-gateway-istio
            port:
              number: 443
EOF
```

Wait for ALB hostnames:
```bash
until kubectl get ingress store-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}' 2>/dev/null | grep -q .; do sleep 3; done
until kubectl get ingress backoffice-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}' 2>/dev/null | grep -q .; do sleep 3; done

export STORE_ALB=$(kubectl get ingress store-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
export BACKOFFICE_ALB=$(kubectl get ingress backoffice-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
echo "store ALB:     $STORE_ALB"
echo "backoffice ALB: $BACKOFFICE_ALB"
```

### Step 6: Create DNSEntries

```bash
kubectl apply -f - <<EOF
apiVersion: dns.gardener.cloud/v1alpha1
kind: DNSEntry
metadata:
  annotations:
    dns.gardener.cloud/class: garden
  name: store
  namespace: kyma-system
spec:
  dnsName: "store.${DOMAIN}"
  targets:
  - ${STORE_ALB}
  ttl: 120
---
apiVersion: dns.gardener.cloud/v1alpha1
kind: DNSEntry
metadata:
  annotations:
    dns.gardener.cloud/class: garden
  name: backoffice
  namespace: kyma-system
spec:
  dnsName: "backoffice.${DOMAIN}"
  targets:
  - ${BACKOFFICE_ALB}
  ttl: 120
EOF
```

Wait for DNS:
```bash
kubectl wait --for=jsonpath='{.status.state}'=Ready dnsentry/store dnsentry/backoffice \
  -n kyma-system --timeout=2m
```

> [!NOTE]
> The `dns.gardener.cloud/class: garden` annotation routes entries to whichever `DNSProvider` covers `${DOMAIN}`. On AWS, ELB hostnames are used directly as targets — no IP resolution required.
>
> **GCP DNS provider:** Add the annotation `dns.gardener.cloud/resolve-targets-to-addresses: "true"` to each DNSEntry — the GCP DNS provider cannot create CNAME records for ELB hostnames and requires IP addresses. The DNS controller resolves the hostname to IPs and writes A records. Keep TTL low (120s) as ALB IPs are not stable.

### Step 7: Verify

```bash
# HTTP redirects to HTTPS
curl -i http://store.${DOMAIN}/uuid
# HTTP/1.1 301 Moved Permanently  Server: awselb/2.0

# HTTPS succeeds end-to-end
curl -ik https://store.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy

curl -ik https://backoffice.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy

# XSS is blocked by WAF
curl -ik "https://store.${DOMAIN}/uuid?q=%3Cscript%3Ealert%281%29%3C%2Fscript%3E"
# HTTP/2 403  server: awselb/2.0
```

## Cleanup  <!-- {docsify-ignore} -->

Delete Cloud Manager resources and wait for them to fully deprovision before deleting the namespace.

> [!NOTE]
> The namespace holds the `wildcard-tls-certs` Secret that the Certificate controller needs to deregister from ACM. Deleting the namespace first leaves the Certificate stuck with a finalizer that must be force-removed.

```bash
kubectl delete ingress store-alb backoffice-alb -n ${NAMESPACE}
kubectl delete dnsentry store backoffice -n kyma-system
kubectl delete wafpolicy store-waf backoffice-waf
kubectl delete certificate.cloud-resources.kyma-project.io wildcard-acm-cert
kubectl wait --for=delete \
  certificate.cloud-resources.kyma-project.io/wildcard-acm-cert \
  wafpolicy/store-waf wafpolicy/backoffice-waf \
  --timeout=10m
kubectl delete httproute store backoffice -n ${NAMESPACE}
kubectl delete gateway store-gateway backoffice-gateway -n ${NAMESPACE}
kubectl delete certificate.cert.gardener.cloud wildcard-tls-cert -n ${NAMESPACE}
kubectl delete deployment store backoffice -n ${NAMESPACE}
kubectl delete service store backoffice -n ${NAMESPACE}
kubectl delete namespace ${NAMESPACE}
```

## Troubleshooting  <!-- {docsify-ignore} -->

### Pod shows 1/1 instead of 2/2

The namespace is missing the `istio-injection: enabled` label. Restart the Pods after labeling:
```bash
kubectl label namespace ${NAMESPACE} istio-injection=enabled
kubectl rollout restart deployment/store deployment/backoffice -n ${NAMESPACE}
```

### HTTPRoute not accepted

```bash
kubectl describe httproute store -n ${NAMESPACE}
# Check status.parents[].conditions for Accepted and ResolvedRefs
```

Common causes: Gateway not yet PROGRAMMED, or `parentRefs` namespace/name mismatch.

### ALB targets unhealthy

Verify port `15021` is listed on the NLB Service and the healthcheck annotation uses the Service port (not nodePort):
```bash
kubectl get svc store-gateway-istio backoffice-gateway-istio -n ${NAMESPACE}
kubectl describe ingress store-alb -n ${NAMESPACE}
```

### HTTPS returns 503

The Gateway HTTPS listener must have no `hostname` field. Verify:
```bash
kubectl get gateway store-gateway -n ${NAMESPACE} -o yaml | grep -A5 'name: https'
# hostname field must be absent
```

### DNS not resolving

```bash
dig store.${DOMAIN}
kubectl get dnsentry store backoffice -n kyma-system
# Check STATUS and TARGETS — should point to ALB hostnames, not NLB
```
