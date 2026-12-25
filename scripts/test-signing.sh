#!/bin/sh
# Signs the fake releases of the installer tests the way the release workflow
# signs real ones, with a certificate authority made on the spot in place of
# Sigstore's. The installer tests source it; it needs openssl.
#
#   make_ca DIR                       the authority: DIR/ca.pem (root, then intermediate)
#   trusting DIR INSTALLER >COPY      the installer, trusting that authority instead of Sigstore's
#   sign_release DIR RELEASE VERSION  writes RELEASE/checksums.txt.sigstore.json for RELEASE/checksums.txt;
#                                     $SIGN_AS and $SIGN_ISSUER change who signs and who vouches for them
#   signature_answers DIR STATUS      DIR/curl, which gets STATUS (503; 000 is no answer) for the signature file
#                                     and runs the real curl for the rest

signer="https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"

# The settings files hold no variables: LibreSSL, which is macOS's openssl,
# reads none from the environment. So each certificate gets a file of its own.
make_ca() {
  mkdir -p "$1"
  cat >"$1/ca.cnf" <<'CNF'
[req]
distinguished_name = dn
[dn]
[ca]
basicConstraints = critical, CA:TRUE
keyUsage = critical, keyCertSign
CNF
  for who in root inter leaf; do
    openssl ecparam -name prime256v1 -genkey -noout -out "$1/$who.key" 2>/dev/null
  done
  openssl req -new -x509 -key "$1/root.key" -subj "/CN=test root" -days 3650 \
    -config "$1/ca.cnf" -extensions ca -out "$1/root.pem"
  openssl req -new -key "$1/inter.key" -subj "/CN=test intermediate" -config "$1/ca.cnf" -out "$1/inter.csr"
  openssl x509 -req -in "$1/inter.csr" -CA "$1/root.pem" -CAkey "$1/root.key" -CAcreateserial \
    -days 3650 -extfile "$1/ca.cnf" -extensions ca -out "$1/inter.pem" 2>/dev/null
  cat "$1/root.pem" "$1/inter.pem" >"$1/ca.pem"
}

trusting() {
  awk -v ca="$1/ca.pem" '
    $0 == "PEM" { skip = 0 }
    !skip { print }
    $0 == "  cat <<'"'"'PEM'"'"'" { skip = 1; while ((getline line <ca) > 0) print line }' "$2"
}

sign_release() {
  ca=$1 release=$2
  issuer_hex=$(printf '%s' "${SIGN_ISSUER:-https://token.actions.githubusercontent.com}" | od -An -tx1 | tr -d ' \n')
  cat >"$ca/leaf.cnf" <<CNF
[req]
distinguished_name = dn
[dn]
[leaf]
keyUsage = critical, digitalSignature
extendedKeyUsage = codeSigning
subjectAltName = critical, URI:${SIGN_AS:-$signer@refs/tags/v$3}
1.3.6.1.4.1.57264.1.1 = DER:$issuer_hex
CNF
  openssl req -new -key "$ca/leaf.key" -subj "/CN=test signer" -config "$ca/leaf.cnf" -out "$ca/leaf.csr"
  openssl x509 -req -in "$ca/leaf.csr" -CA "$ca/inter.pem" -CAkey "$ca/inter.key" -CAcreateserial -days 1 \
    -extfile "$ca/leaf.cnf" -extensions leaf -outform DER -out "$ca/leaf.der" 2>/dev/null
  openssl dgst -sha256 -sign "$ca/leaf.key" -out "$ca/sig" "$release/checksums.txt"
  # Spaces and line breaks as in a real bundle, which has them anywhere.
  printf '{"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",\n "verificationMaterial": {"certificate": {"rawBytes": "%s"}, "tlogEntries": []},\n "messageSignature": {"messageDigest": {"algorithm": "SHA2_256", "digest": "AAAA"}, "signature": "%s"}}\n' \
    "$(openssl base64 -A -in "$ca/leaf.der")" "$(openssl base64 -A -in "$ca/sig")" >"$release/checksums.txt.sigstore.json"
}

signature_answers() {
  mkdir -p "$1"
  case "$2" in
    000) fails_as="52) Empty reply from server" ;;
    *) fails_as="22) The requested URL returned error: $2" ;;
  esac
  cat >"$1/curl" <<EOF
#!/bin/sh
case "\$*" in *checksums.txt.sigstore.json*) ;; *) exec /usr/bin/curl "\$@" ;; esac
case "\$*" in *'%{http_code}'*) printf '%s' '$2' ;; esac
echo 'curl: ($fails_as' >&2
exit ${fails_as%%)*}
EOF
  chmod +x "$1/curl"
}
