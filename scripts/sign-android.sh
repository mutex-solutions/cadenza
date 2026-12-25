#!/bin/sh
# Signs a release build of the Android app with the upload key, for the release
# workflows. The build arrives with React Native's public debug key; the result
# carries the upload key's signature alone, or the script fails.
#
#   sh scripts/sign-android.sh app-release.apk signed/app-release.apk   (or .aab)
#
# Needs ANDROID_UPLOAD_KEYSTORE_BASE64, ANDROID_UPLOAD_KEYSTORE_PASSWORD,
# ANDROID_UPLOAD_KEY_ALIAS, ANDROID_UPLOAD_KEY_PASSWORD, and for an APK ANDROID_HOME.
set -eu
umask 077

in=${1:?usage: sign-android.sh <in.apk|in.aab> <out>}
out=${2:?usage: sign-android.sh <in.apk|in.aab> <out>}
for name in ANDROID_UPLOAD_KEYSTORE_BASE64 ANDROID_UPLOAD_KEYSTORE_PASSWORD ANDROID_UPLOAD_KEY_ALIAS ANDROID_UPLOAD_KEY_PASSWORD; do
	eval "value=\${$name:-}"
	if [ -z "$value" ]; then
		echo "::error::$name is not set (docs/maintainers/android-play-setup.md)." >&2
		exit 1
	fi
done
unset value

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
key=$work/upload.jks
printf '%s' "$ANDROID_UPLOAD_KEYSTORE_BASE64" | base64 -d > "$key"

keytool -exportcert -keystore "$key" -storepass:env ANDROID_UPLOAD_KEYSTORE_PASSWORD \
	-alias "$ANDROID_UPLOAD_KEY_ALIAS" -file "$work/upload.cer" > /dev/null 2>&1 || {
	echo "::error::The upload keystore doesn't open with its password and alias; check the ANDROID_UPLOAD_* secrets." >&2
	exit 1
}
keytool -printcert -file "$work/upload.cer" > "$work/upload.txt"
if grep -q "CN=Android Debug" "$work/upload.txt"; then
	echo "::error::The upload key is the public debug key; check the ANDROID_UPLOAD_* secrets." >&2
	exit 1
fi
want=$(sha256sum "$work/upload.cer" | cut -d ' ' -f 1)

# A refused build says why and leaves no file that looks signed.
refuse() {
	echo "::error::$1" >&2
	rm -f "$out"
	exit 1
}

mkdir -p "$(dirname "$out")"
rm -f "$out"
case "$in" in
*.apk)
	# shellcheck disable=SC2012 # version numbers only
	apksigner="$(ls -d "$ANDROID_HOME"/build-tools/* | sort -V | tail -n 1)/apksigner"
	"$apksigner" sign --ks "$key" --ks-key-alias "$ANDROID_UPLOAD_KEY_ALIAS" \
		--ks-pass env:ANDROID_UPLOAD_KEYSTORE_PASSWORD --key-pass env:ANDROID_UPLOAD_KEY_PASSWORD \
		--v3-signing-enabled false --v4-signing-enabled false --out "$out" "$in" ||
		refuse "apksigner could not sign $in; its reason is above."
	"$apksigner" verify --print-certs "$out" > "$work/signers.txt" || refuse "The signature on $out is not valid."
	got=$(sed -n 's/.*certificate SHA-256 digest: //p' "$work/signers.txt" | sort -u)
	;;
*.aab)
	# jarsigner adds a signature, and Google Play refuses a bundle with two: the
	# old one goes first. zip ends with 12 when there was none.
	cp "$in" "$out"
	zip -q -d "$out" META-INF/MANIFEST.MF 'META-INF/*.SF' 'META-INF/*.RSA' 'META-INF/*.DSA' 'META-INF/*.EC' > /dev/null || [ $? -eq 12 ] ||
		refuse "$in is damaged: zip can't read it."
	jarsigner -keystore "$key" -storepass:env ANDROID_UPLOAD_KEYSTORE_PASSWORD -keypass:env ANDROID_UPLOAD_KEY_PASSWORD \
		-sigalg SHA256withRSA -digestalg SHA-256 "$out" "$ANDROID_UPLOAD_KEY_ALIAS" > "$work/jarsigner.txt" ||
		refuse "jarsigner could not sign $in: $(head -n 1 "$work/jarsigner.txt")"
	jarsigner -verify "$out" | grep -q '^jar verified' || refuse "The signature on $out is not valid."
	keytool -printcert -jarfile "$out" > "$work/signers.txt"
	got=$(sed -n 's/.*SHA256: //p' "$work/signers.txt" | tr -d ':' | tr '[:upper:]' '[:lower:]' | sort -u)
	;;
*)
	refuse "$in is neither an .apk nor an .aab."
	;;
esac
[ "$got" = "$want" ] || refuse "$out is not signed with the upload key alone: want $want, got $got"

# The certificate's fingerprint is public: it goes into assetlinks.json
# (docs/maintainers/android-play-setup.md step 9).
echo "Signed $(basename "$out") with the upload key."
sed -n 's/^[[:space:]]*SHA256: /Upload certificate SHA-256: /p' "$work/upload.txt" | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
