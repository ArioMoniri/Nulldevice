# What machine devices need from the network.
#
# One security group for all device instances. A security group allows
# nothing in unless a rule says so, and no rule here lets devices reach
# each other, so two customers' machines cannot talk. Outbound is limited
# to web, DNS and time: no mail ports, no arbitrary ports.

resource "aws_security_group" "devices" {
  name        = "${local.name}-${var.env}-devices"
  description = "Device instances: no inbound, limited outbound"
  vpc_id      = aws_vpc.main.id
  tags        = { Name = "${local.name}-${var.env}-devices" }
}

locals {
  device_egress = {
    https   = { proto = "tcp", port = 443 }
    http    = { proto = "tcp", port = 80 }
    dns_udp = { proto = "udp", port = 53 }
    dns_tcp = { proto = "tcp", port = 53 }
    ntp     = { proto = "udp", port = 123 }
  }
}

resource "aws_vpc_security_group_egress_rule" "devices" {
  for_each          = local.device_egress
  security_group_id = aws_security_group.devices.id
  description       = each.key
  ip_protocol       = each.value.proto
  from_port         = each.value.port
  to_port           = each.value.port
  cidr_ipv4         = "0.0.0.0/0"
  tags              = { Name = "${local.name}-${var.env}-devices-${each.key}" }
}

output "devices_security_group_id" {
  value = aws_security_group.devices.id
}
