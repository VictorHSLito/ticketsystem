output "tfstate" {
  description = "S3 bucket from ticketsystem managed by terraform"
  value       = aws_s3_bucket.tfstate.bucket
}
