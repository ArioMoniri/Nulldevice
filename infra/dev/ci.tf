# Short-lived access for GitHub Actions: no stored keys. The account's
# existing GitHub OIDC provider is looked up, never created or changed here.

data "aws_iam_openid_connect_provider" "github" {
  url = "https://token.actions.githubusercontent.com"
}

data "aws_iam_policy" "boundary" {
  name = "${local.name}-boundary"
}

data "aws_iam_policy_document" "ci_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [data.aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    # Only workflows running on the main branch of this repository.
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:ref:refs/heads/main"]
    }
  }
}

resource "aws_iam_role" "github_ci" {
  name                 = "${local.name}-github-ci"
  description          = "GitHub Actions on the main branch: read-only, enough to run plan."
  assume_role_policy   = data.aws_iam_policy_document.ci_trust.json
  permissions_boundary = data.aws_iam_policy.boundary.arn
  max_session_duration = 3600
}

data "aws_s3_bucket" "state" {
  bucket = var.state_bucket_name
}

# Read-only: enough for `tofu plan` to detect drift. Applying stays manual.
data "aws_iam_policy_document" "ci_read" {
  statement {
    sid       = "ReadState"
    actions   = ["s3:GetObject", "s3:ListBucket", "s3:GetBucket*", "s3:GetLifecycleConfiguration", "s3:GetEncryptionConfiguration"]
    resources = [data.aws_s3_bucket.state.arn, "${data.aws_s3_bucket.state.arn}/*"]
  }
  statement {
    sid       = "DescribeForPlan"
    actions   = ["ec2:Describe*", "budgets:ViewBudget", "budgets:ListTagsForResource", "iam:Get*", "iam:List*", "tag:GetResources", "sts:GetCallerIdentity"]
    resources = ["*"]
  }
}

resource "aws_iam_role_policy" "ci_read" {
  name   = "${local.name}-ci-read"
  role   = aws_iam_role.github_ci.id
  policy = data.aws_iam_policy_document.ci_read.json
}
