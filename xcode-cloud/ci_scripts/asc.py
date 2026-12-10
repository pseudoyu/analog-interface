#!/usr/bin/env python3
"""Print a token for the App Store Connect API, good for ten minutes: asc.py <.p8> <key id> <issuer id>.

Only Python's own modules and the system's openssl, which Xcode Cloud's machines have. curl sends it: Python's own
certificates may be missing.
"""
import base64
import json
import subprocess
import sys
import time


def b64(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=")


def der_ints(der):
    """The two INTEGERs of a DER SEQUENCE, as an ECDSA signature is."""
    i = 2 if der[1] < 0x80 else 2 + (der[1] & 0x7F)
    out = []
    while i < len(der):
        n = der[i + 1]
        out.append(int.from_bytes(der[i + 2 : i + 2 + n], "big"))
        i += 2 + n
    return out


def main():
    p8, key_id, issuer = sys.argv[1:]
    now = int(time.time())
    head = b64(json.dumps({"alg": "ES256", "kid": key_id, "typ": "JWT"}).encode())
    claims = b64(json.dumps({"iss": issuer, "iat": now, "exp": now + 600, "aud": "appstoreconnect-v1"}).encode())
    signing = head + b"." + claims
    der = subprocess.run(["/usr/bin/openssl", "dgst", "-sha256", "-sign", p8], input=signing, capture_output=True, check=True).stdout
    r, s = der_ints(der)
    print((signing + b"." + b64(r.to_bytes(32, "big") + s.to_bytes(32, "big"))).decode())


if __name__ == "__main__":
    main()
