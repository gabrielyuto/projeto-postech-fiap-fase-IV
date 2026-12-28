terraform {
  backend "s3" {
    bucket       = "toggle-master-tfstate-920669927395-prod"
    key          = "production/terraform.tfstate"
    region       = "us-east-1"
    use_lockfile = true
    encrypt      = true
  }
}