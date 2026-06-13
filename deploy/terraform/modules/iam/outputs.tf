output "external_secrets_role_arn" {
  description = "ARN of the External Secrets Operator IRSA role."
  value       = aws_iam_role.external_secrets.arn
}

output "cluster_autoscaler_role_arn" {
  description = "ARN of the Cluster Autoscaler IRSA role."
  value       = aws_iam_role.cluster_autoscaler.arn
}

output "aws_lb_controller_role_arn" {
  description = "ARN of the AWS Load Balancer Controller IRSA role."
  value       = aws_iam_role.aws_lb_controller.arn
}

output "ebs_csi_driver_role_arn" {
  description = "ARN of the EBS CSI driver IRSA role — pass to the eks module's ebs_csi_driver_role_arn."
  value       = aws_iam_role.ebs_csi_driver.arn
}

output "app_role_arns" {
  description = "Map of application name to IRSA role ARN. Annotate the corresponding Kubernetes service accounts with these ARNs."
  value       = { for k, v in aws_iam_role.app : k => v.arn }
}
