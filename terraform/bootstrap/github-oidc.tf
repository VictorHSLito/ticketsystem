resource "aws_iam_openid_connect_provider" "github" {
  url             = "https://token.actions.githubusercontent.com"
  client_id_list  = ["sts.amazonaws.com"]
  thumbprint_list = ["ab9d0263244dd0326eb67015705a667e79cfe998"]

  tags = {
    "Github Actions IP" = "Github Actions OICD configuration"
  }
}

data "aws_iam_policy_document" "github_dev_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:VictorHSLito@110066926/ticketsystem@1303163967:environment:dev"]
    }
  }
}

resource "aws_iam_role" "github_dev" {
  name               = "GH_Actions_TicketSystem"
  description        = "Role for Github Actions manage AWS resources"
  assume_role_policy = data.aws_iam_policy_document.github_dev_trust.json
}
