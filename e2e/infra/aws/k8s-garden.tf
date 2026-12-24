data "kubernetes_config_map_v1" "garden_info" {
  metadata {
    name      = "gardener-info"
    namespace = "gardener-system-public"
  }
}

locals {
  # gardenerAPIServer holds a YAML document
  garden_issuer_raw = try(yamldecode(data.kubernetes_config_map_v1.garden_info.data["gardenerAPIServer"]).workloadIdentityIssuerURL, "")
  # Full URL (OIDC provider url) and host form without scheme and trailing slash (ARNs, condition keys), as stored by AWS
  issuer_url  = local.garden_issuer_raw
  issuer_host = trimsuffix(trimprefix(local.garden_issuer_raw, "https://"), "/")

  garden_kubeconfig = yamldecode(file(pathexpand(var.garden_kubeconfig_path)))
  garden_context_namespaces = {
    for ctx in try(local.garden_kubeconfig.contexts, []) :
    ctx.name => try(ctx.context.namespace, "")
  }
  garden_namespace = lookup(local.garden_context_namespaces, try(local.garden_kubeconfig["current-context"], ""), "")

  workload_identity_id   = "apiVersion=security.gardener.cloud/v1alpha1,kind=WorkloadIdentity,namespace=${local.garden_namespace},name=${var.workload_identity_name}"
  credentials_binding_id = "apiVersion=security.gardener.cloud/v1alpha1,kind=CredentialsBinding,namespace=${local.garden_namespace},name=${var.credentials_binding_name}"
}

# Fail-fast checks, everything else depends on it.
resource "terraform_data" "preflight" {
  lifecycle {
    precondition {
      condition     = startswith(local.garden_issuer_raw, "https://")
      error_message = "workloadIdentityIssuerURL in the gardenerAPIServer key of gardener-system-public/gardener-info must start with https://, got '${local.garden_issuer_raw}'."
    }
    precondition {
      condition     = local.garden_namespace != "" && local.garden_namespace != "default"
      error_message = "The current context of the Garden kubeconfig must set the project namespace, which must not be empty or 'default'. Got '${local.garden_namespace}'."
    }
  }
}

resource "kubernetes_manifest" "workload_identity" {
  manifest = {
    apiVersion = "security.gardener.cloud/v1alpha1"
    kind       = "WorkloadIdentity"
    metadata = {
      name      = var.workload_identity_name
      namespace = local.garden_namespace
    }
    spec = {
      audiences = [var.garden_audience]
      targetSystem = {
        type = "aws"
        providerConfig = {
          apiVersion = "aws.provider.extensions.gardener.cloud/v1alpha1"
          kind       = "WorkloadIdentityConfig"
          roleARN    = local.role_arn
        }
      }
    }
  }

  # The role ARN is built from names, not references, so order explicitly:
  # on destroy the WorkloadIdentity goes before the IAM resources.
  depends_on = [
    terraform_data.preflight,
    aws_iam_role.wif,
    aws_iam_role_policy_attachment.gardener,
    aws_iam_openid_connect_provider.garden,
  ]

  # takes over fields owned by the former client-side kubectl apply
  field_manager {
    name            = "opentofu"
    force_conflicts = true
  }

  timeouts {
    delete = "3m"
  }
}

resource "kubernetes_manifest" "credentials_binding" {
  manifest = {
    apiVersion = "security.gardener.cloud/v1alpha1"
    kind       = "CredentialsBinding"
    metadata = {
      name      = var.credentials_binding_name
      namespace = local.garden_namespace
    }
    credentialsRef = {
      apiVersion = "security.gardener.cloud/v1alpha1"
      kind       = "WorkloadIdentity"
      name       = kubernetes_manifest.workload_identity.manifest.metadata.name
      namespace  = local.garden_namespace
    }
    provider = {
      type = "aws"
    }
  }

  field_manager {
    name            = "opentofu"
    force_conflicts = true
  }

  # If shoots still hold the binding, deletion hangs on a finalizer: surface it as an error instead of blocking forever.
  timeouts {
    delete = "3m"
  }
}

# Destroy guard. Depends on everything, so it is destroyed first: a refused destroy leaves the setup untouched.
# Destroy-time provisioners can only read self, hence the input map.
resource "terraform_data" "destroy_guard" {
  input = {
    kubeconfig = pathexpand(var.garden_kubeconfig_path)
    namespace  = local.garden_namespace
    binding    = var.credentials_binding_name
  }

  provisioner "local-exec" {
    when        = destroy
    interpreter = ["/bin/bash", "-c"]
    environment = {
      KUBECONFIG = self.input.kubeconfig
      NS         = self.input.namespace
      BINDING    = self.input.binding
    }
    command = <<-EOT
      set -euo pipefail
      shoots=$(kubectl get shoots.core.gardener.cloud -n "$NS" \
        -o jsonpath="{range .items[?(@.spec.credentialsBindingName==\"$BINDING\")]}{.metadata.name}{\"\n\"}{end}")
      if [ -n "$shoots" ]; then
        echo "ERROR: refusing to destroy, these shoots in namespace $NS still use CredentialsBinding $BINDING:" >&2
        echo "$shoots" | sed 's/^/  - /' >&2
        echo "Delete them first." >&2
        exit 1
      fi
    EOT
  }

  depends_on = [
    kubernetes_manifest.workload_identity,
    kubernetes_manifest.credentials_binding,
    aws_iam_role.wif,
    aws_iam_role_policy_attachment.gardener,
    aws_iam_openid_connect_provider.garden,
    aws_iam_policy.gardener,
  ]
}
