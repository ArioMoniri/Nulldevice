# What the control plane needs to give each Linux device its own instance.
#
# - a bucket holding the guest agent binary that device instances download
# - a role for the instance the control plane runs on: launch and remove
#   device instances, read the agent binary, nothing else
# - a security group for the control plane, and the one rule that lets it
#   reach the guest agent on device instances

# Bucket names are global; reuse the random ending of the state bucket.
locals {
  artifacts_bucket = replace(var.state_bucket_name, "tfstate", "artifacts")
}

resource "aws_s3_bucket" "artifacts" {
  bucket        = local.artifacts_bucket
  force_destroy = true
  tags          = { Purpose = "artifacts" }
}

resource "aws_s3_bucket_public_access_block" "artifacts" {
  bucket                  = aws_s3_bucket.artifacts.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_server_side_encryption_configuration" "artifacts" {
  bucket = aws_s3_bucket.artifacts.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "artifacts" {
  bucket = aws_s3_bucket.artifacts.id
  rule {
    id     = "expire-test-results"
    status = "Enabled"
    filter {
      prefix = "e2e/"
    }
    expiration {
      days = 7
    }
  }
}

data "aws_iam_policy_document" "artifacts_tls" {
  statement {
    sid       = "TlsOnly"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.artifacts.arn, "${aws_s3_bucket.artifacts.arn}/*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "artifacts" {
  bucket     = aws_s3_bucket.artifacts.id
  policy     = data.aws_iam_policy_document.artifacts_tls.json
  depends_on = [aws_s3_bucket_public_access_block.artifacts]
}

data "aws_iam_policy_document" "control_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "control" {
  name                 = "${local.name}-${var.env}-control"
  description          = "The control plane: launches and removes device instances."
  assume_role_policy   = data.aws_iam_policy_document.control_trust.json
  permissions_boundary = data.aws_iam_policy.boundary.arn
  max_session_duration = 3600
}

data "aws_iam_policy_document" "control" {
  statement {
    sid       = "Look"
    actions   = ["ec2:DescribeInstances", "ec2:DescribeImages"]
    resources = ["*"]
  }
  # Launching is limited to the device subnets, the devices security group
  # and a short list of instance types. The control plane cannot hand a
  # role to a device: it has no iam:PassRole.
  statement {
    sid     = "LaunchInto"
    actions = ["ec2:RunInstances"]
    resources = concat(aws_subnet.private[*].arn, [
      aws_security_group.devices.arn,
      "arn:aws:ec2:${var.region}::image/ami-*",
      "arn:aws:ec2:${var.region}::snapshot/*",
      "arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:volume/*",
      "arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:network-interface/*",
    ])
  }
  statement {
    sid       = "LaunchTypes"
    actions   = ["ec2:RunInstances"]
    resources = ["arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "ec2:InstanceType"
      values   = var.device_instance_types
    }
  }
  # Tags only on what it is launching, never on existing resources.
  statement {
    sid       = "TagAtLaunch"
    actions   = ["ec2:CreateTags"]
    resources = ["arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:*/*"]
    condition {
      test     = "StringEquals"
      variable = "ec2:CreateAction"
      values   = ["RunInstances"]
    }
  }
  # Only device instances, which carry an installation tag. The control
  # plane's own instance does not, so it cannot be removed this way.
  statement {
    sid       = "Remove"
    actions   = ["ec2:TerminateInstances"]
    resources = ["arn:aws:ec2:${var.region}:${data.aws_caller_identity.current.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/Project"
      values   = [local.name]
    }
    condition {
      test     = "Null"
      variable = "aws:ResourceTag/nulldevice:installation"
      values   = ["false"]
    }
  }
  statement {
    sid       = "ReadAgent"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.artifacts.arn}/agent/*"]
  }
}

resource "aws_iam_role_policy" "control" {
  name   = "${local.name}-control"
  role   = aws_iam_role.control.id
  policy = data.aws_iam_policy_document.control.json
}

resource "aws_iam_instance_profile" "control" {
  name = "${local.name}-${var.env}-control"
  role = aws_iam_role.control.name
}

resource "aws_security_group" "control" {
  name        = "${local.name}-${var.env}-control"
  description = "Control plane: no inbound; out to the web and to device agents"
  vpc_id      = aws_vpc.main.id
  tags        = { Name = "${local.name}-${var.env}-control" }
}

resource "aws_vpc_security_group_egress_rule" "control_https" {
  security_group_id = aws_security_group.control.id
  description       = "https"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  cidr_ipv4         = "0.0.0.0/0"
  tags              = { Name = "${local.name}-${var.env}-control-https" }
}

resource "aws_vpc_security_group_egress_rule" "control_agents" {
  security_group_id            = aws_security_group.control.id
  description                  = "guest agents on devices"
  ip_protocol                  = "tcp"
  from_port                    = var.agent_port
  to_port                      = var.agent_port
  referenced_security_group_id = aws_security_group.devices.id
  tags                         = { Name = "${local.name}-${var.env}-control-agents" }
}

# The only way in to a device: the control plane, on the agent's port.
resource "aws_vpc_security_group_ingress_rule" "devices_agent" {
  security_group_id            = aws_security_group.devices.id
  description                  = "guest agent, from the control plane only"
  ip_protocol                  = "tcp"
  from_port                    = var.agent_port
  to_port                      = var.agent_port
  referenced_security_group_id = aws_security_group.control.id
  tags                         = { Name = "${local.name}-${var.env}-devices-agent" }
}

output "artifacts_bucket" {
  value = aws_s3_bucket.artifacts.bucket
}

output "control_security_group_id" {
  value = aws_security_group.control.id
}

output "control_instance_profile" {
  value = aws_iam_instance_profile.control.name
}

# Who read or wrote what in the artifacts bucket, kept 90 days.
resource "aws_s3_bucket" "logs" {
  bucket        = replace(var.state_bucket_name, "tfstate", "logs")
  force_destroy = true
  tags          = { Purpose = "access-logs" }
}

resource "aws_s3_bucket_public_access_block" "logs" {
  bucket                  = aws_s3_bucket.logs.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "logs" {
  bucket = aws_s3_bucket.logs.id
  rule {
    id     = "expire"
    status = "Enabled"
    filter {}
    expiration {
      days = 90
    }
  }
}

data "aws_iam_policy_document" "logs" {
  statement {
    sid       = "S3WritesAccessLogs"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.logs.arn}/*"]
    principals {
      type        = "Service"
      identifiers = ["logging.s3.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [data.aws_caller_identity.current.account_id]
    }
  }
  statement {
    sid       = "TlsOnly"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.logs.arn, "${aws_s3_bucket.logs.arn}/*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "logs" {
  bucket     = aws_s3_bucket.logs.id
  policy     = data.aws_iam_policy_document.logs.json
  depends_on = [aws_s3_bucket_public_access_block.logs]
}

resource "aws_s3_bucket_logging" "artifacts" {
  bucket        = aws_s3_bucket.artifacts.id
  target_bucket = aws_s3_bucket.logs.id
  target_prefix = "artifacts/"
  depends_on    = [aws_s3_bucket_policy.logs]
}

resource "aws_s3_bucket_logging" "state" {
  bucket        = data.aws_s3_bucket.state.id
  target_bucket = aws_s3_bucket.logs.id
  target_prefix = "state/"
  depends_on    = [aws_s3_bucket_policy.logs]
}
