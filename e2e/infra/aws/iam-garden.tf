locals {
  role_arn = "arn:aws:iam::${var.aws_account_id}:role/${var.role_name}"
}

resource "aws_iam_openid_connect_provider" "garden" {
  url            = local.issuer_url
  client_id_list = [var.garden_audience]
  # no thumbprint_list: AWS validates the issuer itself

  depends_on = [terraform_data.preflight]
}

# Shared policy, fully owned by this stack.
# Do NOT set a description: it is immutable and the existing policy has none, so it would force replacement.
# Destroy fails with DeleteConflict while the policy is still attached to principals outside this stack.
resource "aws_iam_policy" "gardener" {
  name   = var.policy_name
  policy = file("${path.module}/resources/gardener-policy.json")
}

data "aws_iam_policy_document" "trust" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.garden.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "${local.issuer_host}:aud"
      values   = [var.garden_audience]
    }

    # Sub format: gardener.cloud:workloadidentity:<namespace>:<workload-identity-name>:<workload-identity-id>
    # The trailing * matches any WorkloadIdentity id (uid), so recreating the WorkloadIdentity does not break trust.
    condition {
      test     = "StringLike"
      variable = "${local.issuer_host}:sub"
      values   = ["gardener.cloud:workloadidentity:${local.garden_namespace}:${var.workload_identity_name}:*"]
    }
  }
}

resource "aws_iam_role" "wif" {
  name               = var.role_name
  assume_role_policy = data.aws_iam_policy_document.trust.json
}

resource "aws_iam_role_policy_attachment" "gardener" {
  role       = aws_iam_role.wif.name
  policy_arn = aws_iam_policy.gardener.arn
}
