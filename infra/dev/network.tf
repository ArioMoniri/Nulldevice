# A private network: instances live in private subnets and reach the
# internet only outbound, through one NAT gateway. The single public subnet
# holds the NAT gateway and nothing else, and never hands out public
# addresses.

data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  azs = slice(data.aws_availability_zones.available.names, 0, var.az_count)
}

resource "aws_vpc" "main" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags                 = { Name = "${local.name}-${var.env}" }
}

resource "aws_internet_gateway" "main" {
  vpc_id = aws_vpc.main.id
  tags   = { Name = "${local.name}-${var.env}" }
}

resource "aws_subnet" "private" {
  count                   = var.az_count
  vpc_id                  = aws_vpc.main.id
  availability_zone       = local.azs[count.index]
  cidr_block              = cidrsubnet(var.vpc_cidr, 4, count.index)
  map_public_ip_on_launch = false
  tags                    = { Name = "${local.name}-${var.env}-private-${local.azs[count.index]}", Tier = "private" }
}

resource "aws_subnet" "nat" {
  vpc_id                  = aws_vpc.main.id
  availability_zone       = local.azs[0]
  cidr_block              = cidrsubnet(var.vpc_cidr, 8, 255)
  map_public_ip_on_launch = false
  tags                    = { Name = "${local.name}-${var.env}-nat-${local.azs[0]}", Tier = "nat" }
}

resource "aws_eip" "nat" {
  domain = "vpc"
  tags   = { Name = "${local.name}-${var.env}-nat" }
}

resource "aws_nat_gateway" "main" {
  allocation_id = aws_eip.nat.id
  subnet_id     = aws_subnet.nat.id
  tags          = { Name = "${local.name}-${var.env}" }
  depends_on    = [aws_internet_gateway.main]
}

resource "aws_route_table" "nat" {
  vpc_id = aws_vpc.main.id
  tags   = { Name = "${local.name}-${var.env}-nat" }
}

resource "aws_route" "nat_to_internet" {
  route_table_id         = aws_route_table.nat.id
  destination_cidr_block = "0.0.0.0/0"
  gateway_id             = aws_internet_gateway.main.id
}

resource "aws_route_table_association" "nat" {
  subnet_id      = aws_subnet.nat.id
  route_table_id = aws_route_table.nat.id
}

resource "aws_route_table" "private" {
  vpc_id = aws_vpc.main.id
  tags   = { Name = "${local.name}-${var.env}-private" }
}

resource "aws_route" "private_to_nat" {
  route_table_id         = aws_route_table.private.id
  destination_cidr_block = "0.0.0.0/0"
  nat_gateway_id         = aws_nat_gateway.main.id
}

resource "aws_route_table_association" "private" {
  count          = var.az_count
  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private.id
}

# The VPC's default security group lets its members talk to each other and
# out to anywhere. Nothing uses it; with no rules, an instance that lands
# in it by mistake can reach nothing.
resource "aws_default_security_group" "locked" {
  vpc_id = aws_vpc.main.id
  # No tags beyond the project's own: the group had to be tagged by hand
  # once (see self-hosting-aws.md), and the boundary refuses re-tagging.
}
