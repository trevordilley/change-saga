#!/bin/sh
# Called inside the single bounded smoke job after the native SDK upload proof.
set -eu
harness=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cd "$harness/../.."
proof_prefix=$(cat "$harness/.local/linux-prefix")
# Match the running official image architecture, independent of the host CPU.
proof_arch=$(docker image inspect "${MINIO_IMAGE:-change-saga-shared-local-minio:9e49d5e7-go1.26.6}" --format '{{.Architecture}}')
case "$proof_arch" in arm64|amd64) ;; *) echo 'Unsupported proof architecture' >&2; exit 1 ;; esac
"$harness/with-local-env.sh" env CGO_ENABLED=0 GOOS=linux GOARCH="$proof_arch" \
  go test -c -p=1 -o "$harness/.local/fragmentcache-linux.test" ./internal/fragmentcache
cd "$harness"
docker build --progress=plain -f Dockerfile.proof -t change-saga-shared-local-proof:go1.26.6 .
# A fresh process for each case prevents system-root caching between cases.
for proof_case in trusted absent wrong; do
  case "$proof_case" in
    trusted) proof_ca=/ca.crt; proof_expect=trusted ;;
    absent) proof_ca=; proof_expect=untrusted ;;
    wrong) proof_ca=/wrong-ca.crt; proof_expect=untrusted ;;
  esac
  docker compose run --rm --no-deps -T \
    -e CHANGE_SAGA_SHARED_MINIO_PREFIX="$proof_prefix" \
    -e CHANGE_SAGA_SHARED_MINIO_EXPECT_TRUST="$proof_expect" \
    -e SSL_CERT_FILE="$proof_ca" linux-proof
 done
