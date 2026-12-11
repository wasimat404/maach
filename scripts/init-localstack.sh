#!/usr/bin/env bash
# Creates the private KYC bucket in LocalStack and lets the web origin upload to
# it. Safe to run repeatedly. In AWS the bucket comes from Terraform instead.
set -euo pipefail

compose=${COMPOSE:-docker compose}
bucket=${S3_KYC_BUCKET:?S3_KYC_BUCKET is not set}
region=${AWS_REGION:?AWS_REGION is not set}
origin=${WEB_ORIGIN:?WEB_ORIGIN is not set}

awslocal() {
  $compose exec -T localstack awslocal "$@"
}

if ! awslocal s3api head-bucket --bucket "$bucket" >/dev/null 2>&1; then
  awslocal s3api create-bucket --bucket "$bucket" --region "$region" \
    --create-bucket-configuration "LocationConstraint=$region" >/dev/null
fi

# The browser PUTs straight to the bucket with a presigned URL, so the bucket has
# to answer the CORS preflight for our origin and nobody else's.
awslocal s3api put-bucket-cors --bucket "$bucket" --cors-configuration "{
  \"CORSRules\": [{
    \"AllowedOrigins\": [\"$origin\"],
    \"AllowedMethods\": [\"PUT\"],
    \"AllowedHeaders\": [\"content-type\"],
    \"MaxAgeSeconds\": 600
  }]
}"
echo "bucket ${bucket} is ready"
