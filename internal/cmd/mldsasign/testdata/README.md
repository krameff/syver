# mldsasign test fixtures

Every key here is a **throwaway test key**, made by OpenSSL for these tests
and used to sign nothing else. None of them is, or signs for, a Syver release.

`gen.sh` wrote them, with OpenSSL 3.5.10 (`OpenSSL 3.5.10 1 Dec 2026`) in
`debian:trixie@sha256:3cda3ca472ce45507a5109c6a3907093e24d9ae67d55954c9a07a45665dafba2`.
Run again, it keeps the keys and rewrites the message and both signatures;
`message.openssl-det.sig.hex` comes out byte for byte the same.

| File | What it is |
| --- | --- |
| `openssl-test-key.pem` | ML-DSA-87 private key, seed-only PKCS#8 |
| `openssl-test-key.pub.pem` | its public key |
| `other-key.pub.pem` | the public key of a second ML-DSA-87 key |
| `mldsa65-key.pem`, `mldsa65-key.pub.pem` | an ML-DSA-65 key, seed-only, and its public key |
| `seed-and-expanded-key.pem` | ML-DSA-87, holding the seed and the expanded key (OpenSSL's default form) |
| `expanded-only-key.pem` | ML-DSA-87, holding the expanded key without the seed |
| `ed25519-key.pem` | an Ed25519 PKCS#8 key |
| `message.txt` | a checksum-file-like text, LF line endings |
| `message.openssl-det.sig.hex` | OpenSSL's deterministic signature of `message.txt` (`-pkeyopt deterministic:1`), hex |
| `message.openssl.sig.hex` | OpenSSL's default (hedged) signature of `message.txt`, hex |

The tests read `message.txt` with CRLF turned into LF, and the hex files with
surrounding whitespace removed, so a Windows checkout reads the same bytes.
