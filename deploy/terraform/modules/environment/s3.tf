# Two private buckets that must never be one (the API refuses to start if
# they are): shops' KYC documents, which are legal records only an admin
# opens, and the photographs customers attach to reviews and reports, which
# are shown to people.
#
# Nothing in either is public. Browsers upload to and read from them through
# URLs the API signs for five to fifteen minutes.

locals {
  buckets = {
    kyc   = aws_s3_bucket.kyc
    media = aws_s3_bucket.media
  }
}

resource "aws_s3_bucket" "kyc" {
  bucket        = "${local.name}-kyc-${local.account_id}"
  force_destroy = var.force_destroy_buckets
}

resource "aws_s3_bucket" "media" {
  bucket        = "${local.name}-media-${local.account_id}"
  force_destroy = var.force_destroy_buckets
}

resource "aws_s3_bucket_public_access_block" "this" {
  for_each = local.buckets

  bucket = each.value.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "this" {
  for_each = local.buckets

  bucket = each.value.id

  # No ACLs at all: the bucket's policy and IAM decide, nothing else.
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "this" {
  for_each = local.buckets

  bucket = each.value.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# A document or photograph that is deleted or overwritten can be brought
# back. For the KYC bucket that is for good: the documents are records. For
# photographs, for a month (the lifecycle rule below).
resource "aws_s3_bucket_versioning" "this" {
  for_each = local.buckets

  bucket = each.value.id

  versioning_configuration {
    status = "Enabled"
  }
}

data "aws_iam_policy_document" "tls_only" {
  for_each = local.buckets

  statement {
    sid       = "TLSOnly"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [each.value.arn, "${each.value.arn}/*"]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "this" {
  for_each = local.buckets

  bucket = each.value.id
  policy = data.aws_iam_policy_document.tls_only[each.key].json

  depends_on = [aws_s3_bucket_public_access_block.this]
}

# Uploads go straight from the browser to the bucket, so the bucket has to
# tell the browser that the web app's origin, and no other, may do that.
#
# The KYC bucket takes uploads and shows nothing to a page: an admin opens a
# document by following a signed link, which is a navigation and needs no
# CORS. The media bucket also serves photographs to the page.

resource "aws_s3_bucket_cors_configuration" "kyc" {
  bucket = aws_s3_bucket.kyc.id

  cors_rule {
    allowed_origins = [local.web_origin]
    allowed_methods = ["PUT"]
    # The signed URL fixes the content type, so the browser sends it.
    allowed_headers = ["Content-Type"]
    max_age_seconds = 600
  }
}

resource "aws_s3_bucket_cors_configuration" "media" {
  bucket = aws_s3_bucket.media.id

  cors_rule {
    allowed_origins = [local.web_origin]
    allowed_methods = ["PUT", "GET"]
    allowed_headers = ["Content-Type"]
    max_age_seconds = 600
  }
}

# What is under uploads/ is in transit or abandoned. The API copies a
# document it accepts to vendors/ (vendors/documents.go) and a photograph to
# reviews/ or issues/ (orders/photos.go) within the request that attaches it,
# and deletes the upload; whatever is still under uploads/ a day later was
# never attached to anything.

resource "aws_s3_bucket_lifecycle_configuration" "kyc" {
  bucket = aws_s3_bucket.kyc.id

  rule {
    id     = "abandoned-uploads"
    status = "Enabled"

    filter {
      prefix = "uploads/"
    }

    expiration {
      days = var.upload_expiry_days
    }

    noncurrent_version_expiration {
      noncurrent_days = 1
    }
  }

  # Whole bucket. Old versions of kept documents (vendors/) are deliberately
  # not expired.
  rule {
    id     = "housekeeping"
    status = "Enabled"

    filter {}

    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }

    expiration {
      expired_object_delete_marker = true
    }
  }

  depends_on = [aws_s3_bucket_versioning.this]
}

resource "aws_s3_bucket_lifecycle_configuration" "media" {
  bucket = aws_s3_bucket.media.id

  rule {
    id     = "abandoned-uploads"
    status = "Enabled"

    filter {
      prefix = "uploads/"
    }

    expiration {
      days = var.upload_expiry_days
    }

    noncurrent_version_expiration {
      noncurrent_days = 1
    }
  }

  rule {
    id     = "housekeeping"
    status = "Enabled"

    filter {}

    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }

    noncurrent_version_expiration {
      noncurrent_days = var.media_noncurrent_version_days
    }

    expiration {
      expired_object_delete_marker = true
    }
  }

  depends_on = [aws_s3_bucket_versioning.this]
}
