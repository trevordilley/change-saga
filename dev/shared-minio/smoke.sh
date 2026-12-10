#!/bin/sh
# Invoke once through hivecontrol exec oneshot; setup/build/test share its slot.
set -eu
harness=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cd "$harness/../.."
"$harness/setup.sh"
python3 "$harness/storage.py" mechanics
curl --fail --silent --show-error --cacert "$harness/.local/tls/ca.crt" https://127.0.0.1:18443/healthz
proof_prefix="integration/linux-trust-$(date +%s)"
printf '%s\n' "$proof_prefix" > "$harness/.local/linux-prefix"
"$harness/with-local-env.sh" env CHANGE_SAGA_SHARED_MINIO_INTEGRATION=1 CHANGE_SAGA_SHARED_MINIO_PREFIX="$proof_prefix" \
  go test -p=1 -parallel=2 -count=1 -timeout=2m -run '^TestSharedMinIOLocalIntegration$' -v ./internal/fragmentcache
# Compile only the new verifier, without doing a real export or broad test run.
"$harness/with-local-env.sh" go build -p=1 -o "$harness/.local/verify-site" ./dev/shared-minio/verify-site
# No fixture is substituted for a real complete publication.
python3 "$harness/check-local.py"
"$harness/linux-proof.sh"
