#!/usr/bin/env bash
# Creates the two private buckets in LocalStack, one for stores' KYC documents
# and one for the photographs of reviews, and lets the web origin upload to
# them. Safe to run repeatedly. In AWS the buckets come from Terraform instead.
set -euo pipefail

compose=${COMPOSE:-docker compose}
kyc=${S3_KYC_BUCKET:?S3_KYC_BUCKET is not set}
media=${S3_MEDIA_BUCKET:?S3_MEDIA_BUCKET is not set}
region=${AWS_REGION:?AWS_REGION is not set}
origin=${WEB_ORIGIN:?WEB_ORIGIN is not set}

# AWSLOCAL names another way to run awslocal, for where LocalStack was not
# started by compose: CI runs it as a service container and reaches it with
# `docker exec <container> awslocal`.
awslocal() {
  if [ -n "${AWSLOCAL:-}" ]; then
    $AWSLOCAL "$@"
  else
    $compose exec -T localstack awslocal "$@"
  fi
}

for bucket in "$kyc" "$media"; do
  if ! awslocal s3api head-bucket --bucket "$bucket" >/dev/null 2>&1; then
    awslocal s3api create-bucket --bucket "$bucket" --region "$region" \
      --create-bucket-configuration "LocationConstraint=$region" >/dev/null
  fi

  # The browser PUTs straight to the bucket with a presigned URL, so the bucket
  # has to answer the CORS preflight for our origin and nobody else's. Showing a
  # photograph is a plain GET by an <img>, which asks no such permission.
  awslocal s3api put-bucket-cors --bucket "$bucket" --cors-configuration "{
    \"CORSRules\": [{
      \"AllowedOrigins\": [\"$origin\"],
      \"AllowedMethods\": [\"PUT\"],
      \"AllowedHeaders\": [\"content-type\"],
      \"MaxAgeSeconds\": 600
    }]
  }"
  echo "bucket ${bucket} is ready"
done
