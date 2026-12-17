#!/usr/bin/env bash
# Writes the OpenSSL fixtures for mldsasign's tests. Not run by the tests.
#
#   internal/cmd/mldsasign/testdata/gen.sh            keep existing keys
#   internal/cmd/mldsasign/testdata/gen.sh --new-keys  make new keys first
#
# Every key here is a throwaway test key that signs nothing but these
# fixtures. Keys are made by OpenSSL, never by Go, and only when missing (or
# with --new-keys); the message and both signatures are written on every run.
# The deterministic signature depends only on the key and the message, so a
# re-run with the same keys must reproduce message.openssl-det.sig.hex
# exactly. Signatures and the message are hex text, one value per file, so a
# Windows checkout's CRLF conversion cannot change them.
#
# Needs Docker. The image is pinned by digest; README.md records it and the
# OpenSSL version it printed.
set -euo pipefail

IMAGE="debian:trixie@sha256:3cda3ca472ce45507a5109c6a3907093e24d9ae67d55954c9a07a45665dafba2"
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NEW_KEYS=""
case "${1:-}" in
  --new-keys) NEW_KEYS=1 ;;
  "") ;;
  *) echo "usage: $0 [--new-keys]" >&2; exit 2 ;;
esac

docker run --rm -i -e NEW_KEYS="${NEW_KEYS}" -e DEBIAN_FRONTEND=noninteractive \
  --security-opt label=disable -v "${DIR}:/t" -w /t "${IMAGE}" bash -s <<'EOS'
set -euo pipefail
apt-get update -qq >/dev/null
apt-get install -y -qq --no-install-recommends openssl >/dev/null
openssl version

COMMENT="# A throwaway TEST key for mldsasign's tests. It signs nothing else."

# key FILE ALGORITHM FORMAT: a private key from OpenSSL, with the comment line
# first (PEM readers skip it).
key() {
  local f="$1" alg="$2" fmt="$3" tmp
  if [ -f "$f" ] && [ -z "${NEW_KEYS}" ]; then return; fi
  tmp="$(mktemp)"
  if [ -n "$fmt" ]; then
    openssl genpkey -algorithm "$alg" -provparam "ml-dsa.output_formats=$fmt" -out "$tmp"
  else
    openssl genpkey -algorithm "$alg" -out "$tmp"
  fi
  { echo "$COMMENT"; cat "$tmp"; } >"$f"
  rm -f "$tmp"
}

key openssl-test-key.pem ML-DSA-87 seed-only
key other-key.pem ML-DSA-87 seed-only
key mldsa65-key.pem ML-DSA-65 seed-only
key seed-and-expanded-key.pem ML-DSA-87 seed-priv
key expanded-only-key.pem ML-DSA-87 priv-only
key ed25519-key.pem ED25519 ""

openssl pkey -in openssl-test-key.pem -pubout -out openssl-test-key.pub.pem
openssl pkey -in other-key.pem -pubout -out other-key.pub.pem
openssl pkey -in mldsa65-key.pem -pubout -out mldsa65-key.pub.pem
# Only other-key's public half is a fixture.
rm -f other-key.pem

# A checksum-file-like message, LF line endings.
printf '%s  %s\n' \
  "$(printf 'syver' | sha256sum | cut -d' ' -f1)" syver-linux-amd64 \
  "$(printf 'dsyver' | sha256sum | cut -d' ' -f1)" dsyver \
  "$(printf 'pem' | sha256sum | cut -d' ' -f1)" krameff-syver-key-mldsa.pem >message.txt

hexof() { od -An -v -tx1 | tr -d ' \n'; echo; }
openssl pkeyutl -sign -rawin -inkey openssl-test-key.pem -in message.txt -pkeyopt deterministic:1 | hexof >message.openssl-det.sig.hex
openssl pkeyutl -sign -rawin -inkey openssl-test-key.pem -in message.txt | hexof >message.openssl.sig.hex

# What each ML-DSA key's PKCS#8 privateKey holds: "cont [ 0 ]" is the seed
# alone (first byte 0x80), "SEQUENCE" the seed and the expanded key (0x30),
# "OCTET STRING" the expanded key alone (0x04).
for f in openssl-test-key.pem mldsa65-key.pem seed-and-expanded-key.pem expanded-only-key.pem; do
  off="$(openssl asn1parse -in "$f" | awk '/d=1/ && /OCTET STRING/ { sub(/:.*/, "", $1); print $1; exit }')"
  printf '%s: %s\n' "$f" "$(openssl asn1parse -in "$f" -strparse "$off" | head -1 | cut -c1-60)"
done
chown "$(stat -c %u:%g /t)" ./*
EOS
