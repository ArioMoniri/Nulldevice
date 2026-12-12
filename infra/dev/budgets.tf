# One monthly cost budget per alarm amount, counting only spend tagged
# Project=nulldevice. The tag filter sees spend only once the owner has
# activated `Project` as a cost allocation tag in Billing.

resource "aws_budgets_budget" "monthly" {
  for_each = toset([for n in var.budget_limits_usd : tostring(n)])

  name         = "${local.name}-monthly-${each.value}"
  budget_type  = "COST"
  limit_amount = each.value
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  cost_filter {
    name   = "TagKeyValue"
    values = ["user:Project${"$"}nulldevice"]
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    notification_type          = "ACTUAL"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    subscriber_email_addresses = [var.alarm_email]
  }
}
