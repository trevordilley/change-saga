#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
mkdir -p .local/tls .local/gateway .local/aws
: > .local/aws/config
: > .local/aws/credentials
if [ ! -s .local/tls/ca.crt ]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -sha256 \
    -keyout .local/tls/ca.key -out .local/tls/ca.crt \
    -subj '/CN=Change Saga local harness CA' -addext 'basicConstraints=critical,CA:TRUE' \
    -addext 'keyUsage=critical,keyCertSign,cRLSign'
fi
if [ ! -s .local/tls/server.crt ] || ! openssl x509 -in .local/tls/server.crt -noout -ext subjectAltName | grep -q 'DNS:gateway'; then
  openssl req -new -newkey rsa:2048 -nodes -keyout .local/tls/server.key \
    -out .local/tls/server.csr -subj '/CN=127.0.0.1'
  cat > .local/tls/server.ext <<'EXT'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=IP:127.0.0.1,DNS:gateway
EXT
  openssl x509 -req -in .local/tls/server.csr -CA .local/tls/ca.crt \
    -CAkey .local/tls/ca.key -CAcreateserial -days 30 -sha256 \
    -extfile .local/tls/server.ext -out .local/tls/server.crt
fi
if [ ! -s .local/tls/wrong-ca.crt ]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -sha256 \
    -keyout .local/tls/wrong-ca.key -out .local/tls/wrong-ca.crt \
    -subj '/CN=Unrelated harness proof CA' -addext 'basicConstraints=critical,CA:TRUE' \
    -addext 'keyUsage=critical,keyCertSign,cRLSign'
fi
# nginx must read the server key, never the CA private key.
chmod 755 .local .local/tls .local/gateway
chmod 644 .local/tls/server.crt .local/tls/ca.crt .local/tls/wrong-ca.crt
chmod 600 .local/tls/server.key .local/tls/ca.key .local/tls/wrong-ca.key
python3 - <<'PYMAP'
import pathlib
import storage
for namespace in ("current", "mechanics"):
    target = pathlib.Path(".local/gateway") / (namespace + ".map.conf")
    if not target.exists():
        target.write_text(storage.file_map(namespace, storage.SITE, "", [], unpublished=namespace == "current"))
    target.chmod(0o644)
PYMAP
if [ -z "${MINIO_IMAGE:-}" ]; then
  if [ ! -s .local/minio-source.tar.gz ]; then
    curl --fail --location --show-error --max-time 90 \
      https://codeload.github.com/minio/minio/tar.gz/9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a \
      -o .local/minio-source.tar.gz
  fi
  printf '%s\n' '45521908307306e925c98d629e1c17d78c8b72b6ee242b1bfb1409f7d8ee5841  .local/minio-source.tar.gz' | shasum -a 256 -c -
  docker build --progress=plain -f Dockerfile.minio -t change-saga-shared-local-minio:9e49d5e7-go1.26.6 .
else
  # Overrides must already exist locally. Never authenticate or implicitly pull.
  docker image inspect "$MINIO_IMAGE" >/dev/null
fi
docker compose up -d
docker compose exec -T gateway nginx -t
docker compose exec -T gateway nginx -s reload
python3 storage.py init
docker compose ps
docker compose ps -a --format json > .local/containers.json
docker image inspect "${MINIO_IMAGE:-change-saga-shared-local-minio:9e49d5e7-go1.26.6}" > .local/minio-image.json
docker image inspect "${MINIO_IMAGE:-change-saga-shared-local-minio:9e49d5e7-go1.26.6}" --format 'MinIO image ID: {{.Id}}; repo digests: {{json .RepoDigests}}'
printf '%s\n' 'Site: http://127.0.0.1:18080/current/ (503 until verified upload)' 'Shared reader: https://127.0.0.1:18443/shared/'
