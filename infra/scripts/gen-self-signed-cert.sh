#!/usr/bin/env sh
# Генерирует самоподписанный TLS-сертификат для внутренней сети института (§6.4).
set -eu

CERT_DIR="${CERT_DIR:-infra/nginx/certs}"
DOMAIN="${1:-unitrack.local}"
DAYS="${DAYS:-825}"

mkdir -p "$CERT_DIR"
openssl req -x509 -nodes -newkey rsa:2048 -days "$DAYS" \
  -keyout "$CERT_DIR/unitrack.key" \
  -out "$CERT_DIR/unitrack.crt" \
  -subj "/CN=$DOMAIN/O=UniTrack" \
  -addext "subjectAltName=DNS:$DOMAIN,DNS:localhost,IP:127.0.0.1"

chmod 600 "$CERT_DIR/unitrack.key"
chmod 644 "$CERT_DIR/unitrack.crt"
echo "[tls] сертификат создан в $CERT_DIR (unitrack.crt, unitrack.key)"
