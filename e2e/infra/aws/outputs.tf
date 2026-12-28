output "github_peering_target_role_arn" {
  description = "Role assumed by the GitHub e2e workflow to run e2e/tf/aws-peering-target"
  value       = aws_iam_role.github_peering_target.arn
}
