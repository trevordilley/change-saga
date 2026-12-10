#!/bin/sh
set -eu
harness=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
[ -f "$harness/.local/tls/ca.crt" ] || { echo 'Run setup.sh first.' >&2; exit 1; }
# Explicit fake static credentials prevent profile/process/metadata discovery.
exec env -u AWS_PROFILE -u AWS_DEFAULT_PROFILE -u AWS_SESSION_TOKEN \
  -u AWS_WEB_IDENTITY_TOKEN_FILE -u AWS_ROLE_ARN -u AWS_ROLE_SESSION_NAME \
  -u AWS_CONTAINER_CREDENTIALS_RELATIVE_URI -u AWS_CONTAINER_CREDENTIALS_FULL_URI \
  AWS_ACCESS_KEY_ID=changesaga-local-only \
  AWS_SECRET_ACCESS_KEY=changesaga-local-only-secret \
  AWS_REGION=us-east-1 AWS_DEFAULT_REGION=us-east-1 \
  AWS_CONFIG_FILE="$harness/.local/aws/config" \
  AWS_SHARED_CREDENTIALS_FILE="$harness/.local/aws/credentials" \
  AWS_EC2_METADATA_DISABLED=true AWS_IGNORE_CONFIGURED_ENDPOINT_URLS=false \
  AWS_ENDPOINT_URL_S3=http://127.0.0.1:18090 \
  SSL_CERT_FILE="$harness/.local/tls/ca.crt" \
  NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost \
  GOTOOLCHAIN=go1.26.6 GOMEMLIMIT=512MiB GOMAXPROCS=2 "$@"
