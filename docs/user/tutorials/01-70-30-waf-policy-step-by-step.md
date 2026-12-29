# Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Step-by-Step

This guide deploys two applications (`store` and `backoffice`) in a Kyma cluster and exposes them through dedicated Istio ingress gateways using the Kubernetes Gateway API, with an AWS ALB per app providing HTTPS termination, HTTP→HTTPS redirect, end-to-end TLS, and AWS WAF protection.

The guide builds up the stack in stages with a testable checkpoint at each one, making it useful for understanding each layer or debugging unfamiliar environments. For the fastest path to a running stack, see [Exposing Applications with Kubernetes Gateway API, ALB, and WAF — Quickstart](./01-70-20-waf-policy-quickstart.md) instead.

## Prerequisites  <!-- {docsify-ignore} -->

* You have the Cloud Manager module added (provides `Certificate` and `WafPolicy` CRDs).
* Verify the Kyma Istio module is added. It's added by default; it installs Kubernetes Gateway API CRDs and provisions the `istio` GatewayClass.
* You have a valid domain covered by a Gardener DNSProvider. Setting it up requires two resources in the cluster: a `Secret` holding the provider credentials and a `DNSProvider` resource that references it. See Stage 0 below for step-by-step instructions using GCP Cloud DNS; the same two-resource pattern applies to other providers (AWS Route 53, Azure DNS, etc.) — substitute the appropriate `type` and credential key.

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
<app>-gateway-istio Pod  (dedicated, terminates ALB→Istio TLS with wildcard-tls-certs)
  ↓
<app>-gateway  (Gateway, HTTPS listener with no hostname)
  ↓
HTTPRoute → <app> Service (ClusterIP) → <app> Pod (2/2 with Istio sidecar)
```

When a Gateway with `gatewayClassName: istio` is created, Istio's Gateway API deployment controller automatically provisions a dedicated Deployment, Pod, and LoadBalancer Service named `<gateway-name>-istio`. This is fully isolated from the shared `istio-ingressgateway`.

### Deployment stages

| Stage | What it builds | Test checkpoint |
|-------|---------------|-----------------|
| 0 | Custom domain — GCP SA Secret + DNSProvider | DNSProvider Ready |
| A | Namespace, TLS cert, apps, Gateways, HTTPRoutes | App Pods running 2/2 |
| B | DNSEntries → NLBs | HTTPS using domain through NLBs |
| C | ALB Ingresses (HTTP only) | HTTP using ALB hostnames + Host header |
| D | DNS switch to ALBs | HTTP using domain through ALBs |
| E | Certificate + HTTPS on ALBs | HTTP redirects, HTTPS end-to-end |
| F | WafPolicies + WAF attachment | XSS blocked, normal traffic passes |

## Steps  <!-- {docsify-ignore} -->

### Set environment variables

> [!NOTE]
> Replace the domain with the actual domain of your Kyma cluster.

```bash
export DOMAIN="custom.phx.dev.kyma.ondemand.com"
export NAMESPACE="store"
echo "Domain: $DOMAIN  Namespace: $NAMESPACE"
```

---

## Stage 0: Custom Domain Setup

Skip this stage if a `DNSProvider` covering `${DOMAIN}` already exists in the cluster.

The steps below use GCP Cloud DNS. For other providers substitute the appropriate `type` field and credential key name.

### Step 0.1: Create the GCP service account Secret

The DNSProvider needs a GCP service account key with DNS administrator permissions on the Cloud DNS zone.

```bash
export DNS_PROVIDER_NAME="gcp-clouddns-provider"
export DNS_PROVIDER_NAMESPACE="default"
export GCP_SA_JSON_PATH="/path/to/sa.json"
```

```bash
kubectl create secret generic ${DNS_PROVIDER_NAME} \
  --namespace=${DNS_PROVIDER_NAMESPACE} \
  --from-file=serviceaccount.json=${GCP_SA_JSON_PATH}
```

> [!NOTE]
> The key name must be `serviceaccount.json` — the Gardener DNS controller for `google-clouddns` requires this exact key.

### Step 0.2: Create the DNSProvider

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
> The `dns.gardener.cloud/class: garden` annotation tells the Gardener DNS controller to pick up this provider. Without it the provider is ignored.
>
> **GCP DNS note:** GCP Cloud DNS does not support CNAME records for ELB hostnames. When creating `DNSEntry` resources that target ALB or NLB hostnames (Stages B and D), add the annotation `dns.gardener.cloud/resolve-targets-to-addresses: "true"` to each `DNSEntry`. The DNS controller resolves the hostname to IPs and writes A records. Keep TTL low (120s) as ALB IPs change over time.

---

## Stage A: App and Gateway Stack

### Step 1: Create namespace with Istio injection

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

Wait for the certificate to be issued (~30 seconds):
```bash
kubectl wait --for=condition=Ready certificate.cert.gardener.cloud/wildcard-tls-cert \
  -n ${NAMESPACE} --timeout=5m
kubectl get secret wildcard-tls-certs -n ${NAMESPACE}
# NAME                  TYPE                DATA   AGE
# wildcard-tls-certs    kubernetes.io/tls   3      ...
```

### Step 3: Deploy both applications

Replace the `httpbin` deployments below with your own applications. Requirements:
- Pods run in the Istio-injected namespace (sidecar is injected automatically).
- A ClusterIP Service exposes each app on a known port.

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
EOF
```

Verify that the Pods show `2/2` (app container + Istio sidecar):
```bash
kubectl wait --for=condition=ready pod -l app=store -n ${NAMESPACE} --timeout=120s
kubectl wait --for=condition=ready pod -l app=backoffice -n ${NAMESPACE} --timeout=120s
kubectl get pods -n ${NAMESPACE}
# store-xxxxxxxxx-xxxxx         2/2     Running
# backoffice-xxxxxxxxx-xxxxx    2/2     Running
```

### Step 4: Create Gateways

> [!NOTE]
> The HTTPS listener intentionally omits `hostname`. When the ALB connects to the backend over HTTPS it does not forward the original client SNI, so the Gateway must accept any SNI. The Kubernetes Gateway API rejects a bare `*` — omitting the field entirely is the correct solution.
>
> The `aws-load-balancer-internal: "true"` annotation makes Istio provision each NLB as internal — they are intermediate hops from the ALBs and do not need to be publicly reachable.
>
> No `ReferenceGrant` is needed — `wildcard-tls-certs` is in the same namespace as both Gateways.

```bash
kubectl apply -f - <<EOF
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
EOF
```

Wait for Istio to provision the dedicated Pods and NLB Services:
```bash
kubectl wait --for=condition=Programmed gateway/store-gateway gateway/backoffice-gateway \
  -n ${NAMESPACE} --timeout=3m

kubectl get svc store-gateway-istio backoffice-gateway-istio -n ${NAMESPACE}
# NAME                       TYPE           EXTERNAL-IP
# store-gateway-istio        LoadBalancer   internal-<nlb>.us-east-1.elb.amazonaws.com
# backoffice-gateway-istio   LoadBalancer   internal-<nlb>.us-east-1.elb.amazonaws.com
```

### Step 5: Create HTTPRoutes

```bash
kubectl apply -f - <<EOF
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

Verify:
```bash
kubectl get httproute store backoffice -n ${NAMESPACE} \
  -o jsonpath='{range .items[*]}{.metadata.name}: {.status.parents[0].conditions[?(@.type=="Accepted")].message}{"\n"}{end}'
# store: Route was valid, bound to 2 parents
# backoffice: Route was valid, bound to 2 parents
```

---

## Stage B: DNS

### Step 6: Create DNSEntries pointing to NLBs

Get the NLB hostnames assigned to each dedicated gateway Service:
```bash
export STORE_NLB=$(kubectl get svc store-gateway-istio -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
export BACKOFFICE_NLB=$(kubectl get svc backoffice-gateway-istio -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
echo "store NLB:      $STORE_NLB"
echo "backoffice NLB: $BACKOFFICE_NLB"
```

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
  - ${STORE_NLB}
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
  - ${BACKOFFICE_NLB}
  ttl: 120
EOF
```

Verify and test:
```bash
kubectl get dnsentry store backoffice -n kyma-system
# STATUS: Ready

curl -ik https://store.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy

curl -ik https://backoffice.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy
```

---

## Stage C: ALB

### Step 7: Verify IngressClass exists

The ALB controller runs in the Gardener seed cluster, not in your cluster, so the `IngressClass` is not auto-provisioned. Check and create it if missing:

```bash
kubectl get ingressclass alb
```

If it does not exist:
```bash
kubectl apply -f - <<EOF
apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata:
  name: alb
spec:
  controller: ingress.k8s.aws/alb
EOF
```

### Step 8: Create ALB Ingresses (HTTP only)

Start with HTTP only to verify end-to-end connectivity before adding TLS.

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
    alb.ingress.kubernetes.io/backend-protocol: HTTP
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP":80}]'
    alb.ingress.kubernetes.io/healthcheck-path: /healthz/ready
    alb.ingress.kubernetes.io/healthcheck-port: "15021"
    alb.ingress.kubernetes.io/healthcheck-protocol: HTTP
    alb.ingress.kubernetes.io/success-codes: '200'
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
              number: 80
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: backoffice-alb
  namespace: ${NAMESPACE}
  annotations:
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/target-type: instance
    alb.ingress.kubernetes.io/backend-protocol: HTTP
    alb.ingress.kubernetes.io/listen-ports: '[{"HTTP":80}]'
    alb.ingress.kubernetes.io/healthcheck-path: /healthz/ready
    alb.ingress.kubernetes.io/healthcheck-port: "15021"
    alb.ingress.kubernetes.io/healthcheck-protocol: HTTP
    alb.ingress.kubernetes.io/success-codes: '200'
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
              number: 80
EOF
```

Wait for ALBs to be provisioned (2–3 minutes), then test with Host headers before switching DNS:
```bash
kubectl get ingress store-alb backoffice-alb -n ${NAMESPACE} -w
# Wait until ADDRESS is populated for both

export STORE_ALB=$(kubectl get ingress store-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
export BACKOFFICE_ALB=$(kubectl get ingress backoffice-alb -n ${NAMESPACE} \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')

curl -i "http://${STORE_ALB}/uuid" -H "Host: store.${DOMAIN}"
# HTTP/1.1 200 OK  server: istio-envoy

curl -i "http://${BACKOFFICE_ALB}/uuid" -H "Host: backoffice.${DOMAIN}"
# HTTP/1.1 200 OK  server: istio-envoy
```

---

## Stage D: DNS Switch

### Step 9: Switch DNSEntries to ALBs

Update both DNSEntries to point to the ALB hostnames. This routes all external traffic through the ALBs.

```bash
kubectl patch dnsentry store -n kyma-system --type=merge -p \
  "{\"spec\":{\"targets\":[\"${STORE_ALB}\"]}}"

kubectl patch dnsentry backoffice -n kyma-system --type=merge -p \
  "{\"spec\":{\"targets\":[\"${BACKOFFICE_ALB}\"]}}"

kubectl get dnsentry store backoffice -n kyma-system
# STATUS: Ready  TARGETS: ALB hostnames
```

Test HTTP using the domain:
```bash
curl -i http://store.${DOMAIN}/uuid
# HTTP/1.1 200 OK  server: istio-envoy

curl -i http://backoffice.${DOMAIN}/uuid
# HTTP/1.1 200 OK  server: istio-envoy
```

---

## Stage E: Certificate and HTTPS

### Step 10: Import certificate into ACM

Import the wildcard TLS secret into AWS Certificate Manager using the Cloud Manager `Certificate` resource. This single ACM import covers all subdomains.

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
EOF
```

Wait and retrieve the ACM ARN:
```bash
kubectl wait --for=condition=Ready certificate.cloud-resources.kyma-project.io/wildcard-acm-cert \
  --timeout=5m

export CERT_ARN=$(kubectl get certificate.cloud-resources.kyma-project.io wildcard-acm-cert \
  -o jsonpath='{.status.providerId}')
echo "ACM ARN: $CERT_ARN"
# arn:aws:acm:us-east-1:...:certificate/...
```

### Step 11: Enable HTTPS on both ALBs

Update both ALB Ingresses to add HTTPS:443 with the ACM certificate, HTTP→HTTPS redirect, and end-to-end TLS to the backend.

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

Wait ~30 seconds, then test:
```bash
# HTTP redirects to HTTPS
curl -i http://store.${DOMAIN}/uuid
# HTTP/1.1 301 Moved Permanently  Server: awselb/2.0

# HTTPS succeeds end-to-end
curl -ik https://store.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy

curl -ik https://backoffice.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy
```

---

## Stage F: WAF

### Step 12: Create WafPolicies

Create a WAF policy per app. The `spec.payload` is the raw AWS WAF `CreateWebACL` JSON body. Each app gets its own WebACL, providing independent WAF protection.

> [!NOTE]
> WebACL creation takes 2–3 minutes each. Both WafPolicies are provisioned in parallel.

```bash
kubectl apply -f - <<EOF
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

Wait and retrieve the WebACL ARNs:
```bash
kubectl wait --for=condition=Ready wafpolicy/store-waf wafpolicy/backoffice-waf \
  --timeout=20m

export STORE_WAF_ARN=$(kubectl get wafpolicy store-waf \
  -o jsonpath='{.status.providerId}')
export BACKOFFICE_WAF_ARN=$(kubectl get wafpolicy backoffice-waf \
  -o jsonpath='{.status.providerId}')
echo "store WAF ARN:      $STORE_WAF_ARN"
echo "backoffice WAF ARN: $BACKOFFICE_WAF_ARN"
# arn:aws:wafv2:us-east-1:...:regional/webacl/...
```

### Step 13: Attach WAF to ALBs

```bash
kubectl patch ingress store-alb -n ${NAMESPACE} --type=merge -p \
  "{\"metadata\":{\"annotations\":{\"alb.ingress.kubernetes.io/wafv2-acl-arn\":\"${STORE_WAF_ARN}\"}}}"

kubectl patch ingress backoffice-alb -n ${NAMESPACE} --type=merge -p \
  "{\"metadata\":{\"annotations\":{\"alb.ingress.kubernetes.io/wafv2-acl-arn\":\"${BACKOFFICE_WAF_ARN}\"}}}"
```

Wait ~30 seconds for the WAF to attach, then test:
```bash
# XSS is blocked by WAF
curl -ik "https://store.${DOMAIN}/uuid?q=%3Cscript%3Ealert%281%29%3C%2Fscript%3E"
# HTTP/2 403  server: awselb/2.0

# Normal traffic passes
curl -ik https://store.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy

curl -ik https://backoffice.${DOMAIN}/uuid
# HTTP/2 200  server: istio-envoy
```

---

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

> [!WARNING]
> Do not delete `IngressClass alb` if it is shared with other workloads.

---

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

The healthcheck hits port `15021` on the `<gateway-name>-istio` Service. Verify:
```bash
kubectl get svc store-gateway-istio backoffice-gateway-istio -n ${NAMESPACE}
# Confirm port 15021 is listed
kubectl describe ingress store-alb -n ${NAMESPACE}
# Check Events for target group registration errors
```

### HTTPS returns 503 after switching to backend-protocol HTTPS

The Gateway HTTPS listener must have no `hostname` field (not even `*`). Verify:
```bash
kubectl get gateway store-gateway -n ${NAMESPACE} -o yaml | grep -A5 'name: https'
# hostname field must be absent
```

Also verify the TLS secret is present and the Gardener Certificate is Ready:
```bash
kubectl get secret wildcard-tls-certs -n ${NAMESPACE}
kubectl get certificate.cert.gardener.cloud wildcard-tls-cert -n ${NAMESPACE}
```

### DNS still resolving to NLB after Stage D

Re-run the patch commands from Step 9. If DNS resolves to the NLB hostname, the ALB is not in the path and WAF is not active.

```bash
dig store.${DOMAIN}
kubectl get dnsentry store backoffice -n kyma-system
# Check STATUS and TARGETS — should point to ALB hostnames
```

### WAF not blocking after attach

ALB WAF attachment takes ~30 seconds to propagate. If still not blocking after 60 seconds, verify the ARN is set on the Ingress:
```bash
kubectl get ingress store-alb -n ${NAMESPACE} \
  -o jsonpath='{.metadata.annotations.alb\.ingress\.kubernetes\.io/wafv2-acl-arn}'
# Should be non-empty
```
