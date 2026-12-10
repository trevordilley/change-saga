#!/bin/sh
set -eu
[ "$#" -eq 1 ] || { echo 'usage: upload-site.sh COMPLETED_EXPORT_DIRECTORY' >&2; exit 2; }
export_root=$(CDPATH= cd -- "$1" && pwd)
harness=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
[ -f "$export_root/manifest.json" ] || { echo 'Refusing export without manifest.json' >&2; exit 1; }
cd "$harness/../.."
# Run this whole command through the host FIFO queue; never regenerate an export.
"$harness/with-local-env.sh" go run -p=1 ./dev/shared-minio/verify-site "$export_root"
python3 "$harness/storage.py" upload-site "$export_root"
