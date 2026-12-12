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

# Daily budgets: an early warning for a runaway or an attack on our costs.
# A monthly alarm can take weeks to fire; these fire the day spend jumps.
# AWS updates cost data a few times a day, so expect a delay of hours, not
# minutes. The fast guard is in the control plane: a hard limit on devices
# and per-account limits.
resource "aws_budgets_budget" "daily" {
  for_each = toset([for n in var.daily_budget_limits_usd : tostring(n)])

  name         = "${local.name}-daily-${each.value}"
  budget_type  = "COST"
  limit_amount = each.value
  limit_unit   = "USD"
  time_unit    = "DAILY"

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
