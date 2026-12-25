#!/bin/bash
# Signs the unsigned iOS archive for TestFlight and exports the .ipa, on a Mac
# (ios-testflight.yml). It runs only Apple's tools. The archive's app and share
# extension carry an ad-hoc signature that names their entitlements; the script
# fails when the exported ones lack any of them.
#
#   bash scripts/sign-ios.sh Cadenza.xcarchive out-dir
#
# Needs APPLE_TEAM_ID, IOS_DIST_P12_BASE64, IOS_DIST_P12_PASSWORD, IOS_PROFILE_BASE64,
# IOS_PROFILE_NAME (the app), IOS_SHARE_PROFILE_BASE64 and IOS_SHARE_PROFILE_NAME
# (the share extension).
set -euo pipefail
umask 077

archive=${1:?usage: sign-ios.sh <archive> <out-dir>}
out=${2:?usage: sign-ios.sh <archive> <out-dir>}
app_id=solutions.mutex.cadenza
for name in APPLE_TEAM_ID IOS_DIST_P12_BASE64 IOS_DIST_P12_PASSWORD IOS_PROFILE_BASE64 IOS_PROFILE_NAME IOS_SHARE_PROFILE_BASE64 IOS_SHARE_PROFILE_NAME; do
	if [ -z "${!name:-}" ]; then
		echo "::error::$name is not set (docs/maintainers/ios-testflight-setup.md)." >&2
		exit 1
	fi
done

work=$(mktemp -d)
keychain=$work/signing.keychain-db
profiles="$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles"
installed=()
cleanup() {
	security delete-keychain "$keychain" 2> /dev/null || true
	rm -rf "$work" ${installed[@]+"${installed[@]}"}
}
trap cleanup EXIT

printf '%s' "$IOS_DIST_P12_BASE64" | base64 -d > "$work/dist.p12"
password=$(openssl rand -hex 16)
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
security import "$work/dist.p12" -k "$keychain" -P "$IOS_DIST_P12_PASSWORD" -T /usr/bin/codesign > /dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$keychain" > /dev/null
security list-keychains -d user -s "$keychain" login.keychain-db

mkdir -p "$profiles"
for content in "$IOS_PROFILE_BASE64" "$IOS_SHARE_PROFILE_BASE64"; do
	printf '%s' "$content" | base64 -d > "$work/next.mobileprovision"
	security cms -D -i "$work/next.mobileprovision" > "$work/profile.plist"
	uuid=$(python3 -c 'import plistlib, sys; print(plistlib.load(open(sys.argv[1], "rb"))["UUID"])' "$work/profile.plist")
	mv "$work/next.mobileprovision" "$profiles/$uuid.mobileprovision"
	installed+=("$profiles/$uuid.mobileprovision")
done

python3 - "$work/options.plist" "$app_id" << 'PY'
import os, plistlib, sys

path, app = sys.argv[1:]
with open(path, "wb") as f:
    plistlib.dump({
        "method": "app-store",
        "signingStyle": "manual",
        "teamID": os.environ["APPLE_TEAM_ID"],
        "provisioningProfiles": {
            app: os.environ["IOS_PROFILE_NAME"],
            app + ".share-extension": os.environ["IOS_SHARE_PROFILE_NAME"],
        },
    }, f)
PY
xcodebuild -exportArchive -archivePath "$archive" -exportOptionsPlist "$work/options.plist" -exportPath "$out"

unzip -q "$out/Cadenza.ipa" -d "$work/ipa"
for part in Cadenza.app Cadenza.app/PlugIns/CadenzaShare.appex; do
	signed=$work/ipa/Payload/$part
	codesign --verify --strict "$signed"
	codesign -d --entitlements - --xml "$archive/Products/Applications/$part" > "$work/asked.plist"
	codesign -d --entitlements - --xml "$signed" > "$work/got.plist"
	id=$app_id
	case "$part" in *.appex) id=$app_id.share-extension ;; esac
	python3 - "$work/asked.plist" "$work/got.plist" "$APPLE_TEAM_ID.$id" << 'PY'
import plistlib, sys

asked, got = (plistlib.load(open(path, "rb")) for path in sys.argv[1:3])
want = {**asked, "application-identifier": sys.argv[3], "get-task-allow": False}
wrong = sorted(key for key in want if got.get(key) != want[key])
if not asked or wrong:
    sys.exit(f"::error::{sys.argv[3]} is signed without the right entitlements: {wrong or 'the archive names none'}")
PY
done
echo "Signed Cadenza.ipa for TestFlight."
