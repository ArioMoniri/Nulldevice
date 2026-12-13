output "vpc_id" {
  value = aws_vpc.main.id
}

output "private_subnet_ids" {
  value = aws_subnet.private[*].id
}

output "ci_role_name" {
  value = aws_iam_role.github_ci.name
}
