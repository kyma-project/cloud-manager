# GitHub Actions OIDC trust, used by the e2e workflow only to run e2e/tf/aws-peering-target.
# See https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws

locals {
  github_issuer_url  = "https://token.actions.githubusercontent.com"
  github_issuer_host = "token.actions.githubusercontent.com"
  github_audience    = "sts.amazonaws.com"
}

resource "aws_iam_openid_connect_provider" "github" {
  url            = local.github_issuer_url
  client_id_list = [local.github_audience]
  # no thumbprint_list: AWS validates the issuer itself
}

# Policy covers only the actions performed by e2e/tf/aws-peering-target.
resource "aws_iam_policy" "github_peering_target" {
  name   = var.github_policy_name
  policy = file("${path.module}/resources/github-peering-target-policy.json")
}

data "aws_iam_policy_document" "github_trust" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "${local.github_issuer_host}:aud"
      values   = [local.github_audience]
    }

    # Sub format: repo:<owner>/<repo>:<ref|environment|pull_request ...>
    # Any workflow run of the repository, so e2e can be dispatched from any branch.
    condition {
      test     = "StringLike"
      variable = "${local.github_issuer_host}:sub"
      values   = ["repo:${var.github_repository}:*"]
    }
  }
}

resource "aws_iam_role" "github_peering_target" {
  name                 = var.github_role_name
  assume_role_policy   = data.aws_iam_policy_document.github_trust.json
  max_session_duration = var.github_max_session_duration
}

resource "aws_iam_role_policy_attachment" "github_peering_target" {
  role       = aws_iam_role.github_peering_target.name
  policy_arn = aws_iam_policy.github_peering_target.arn
}
