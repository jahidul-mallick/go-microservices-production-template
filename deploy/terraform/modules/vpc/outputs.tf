output "vpc_id" {
  description = "ID of the created VPC."
  value       = aws_vpc.this.id
}

output "vpc_cidr" {
  description = "CIDR block of the VPC."
  value       = aws_vpc.this.cidr_block
}

output "public_subnet_ids" {
  description = "List of public subnet IDs (one per AZ)."
  value       = aws_subnet.public[*].id
}

output "private_subnet_ids" {
  description = "List of private subnet IDs (one per AZ). Pass these to EKS, RDS, ElastiCache, MSK."
  value       = aws_subnet.private[*].id
}

output "availability_zones" {
  description = "AZs used by this VPC module."
  value       = local.azs
}

output "nat_gateway_ids" {
  description = "IDs of NAT gateways provisioned."
  value       = aws_nat_gateway.this[*].id
}

output "internet_gateway_id" {
  description = "ID of the Internet Gateway."
  value       = aws_internet_gateway.this.id
}
