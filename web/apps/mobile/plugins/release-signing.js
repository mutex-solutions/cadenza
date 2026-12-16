// Expo config plugin: sign release builds with your Play upload key when it is
// provided, so Google Play accepts the bundle.
//
// The key comes from environment variables set by CI (never from the repo):
//   CADENZA_UPLOAD_STORE_FILE      path to the upload keystore (.jks)
//   CADENZA_UPLOAD_STORE_PASSWORD  keystore password
//   CADENZA_UPLOAD_KEY_ALIAS       key alias
//   CADENZA_UPLOAD_KEY_PASSWORD    key password
// A release build fails when the key is missing. The only way to debug-sign
// one is to set CADENZA_ALLOW_DEBUG_SIGNING=1 explicitly, for an emulator or
// sideload test APK.
const { withAppBuildGradle } = require("expo/config-plugins");

const REQUIRED_ENV = [
  "CADENZA_UPLOAD_STORE_FILE",
  "CADENZA_UPLOAD_STORE_PASSWORD",
  "CADENZA_UPLOAD_KEY_ALIAS",
  "CADENZA_UPLOAD_KEY_PASSWORD",
];

const RELEASE_CONFIG = `
        release {
            // Play upload key, from CI environment variables (see plugins/release-signing.js).
            if (System.getenv('CADENZA_ALLOW_DEBUG_SIGNING') == '1') {
                storeFile signingConfigs.debug.storeFile
                storePassword signingConfigs.debug.storePassword
                keyAlias signingConfigs.debug.keyAlias
                keyPassword signingConfigs.debug.keyPassword
            } else {
                def missing = [${REQUIRED_ENV.map((name) => `'${name}'`).join(", ")}].findAll { !System.getenv(it) }
                if (!missing.isEmpty()) {
                    throw new GradleException("Release signing is missing " + missing.join(', ') + ". Set the upload key variables, or CADENZA_ALLOW_DEBUG_SIGNING=1 for an intentionally debug-signed test build.")
                }
                storeFile file(System.getenv('CADENZA_UPLOAD_STORE_FILE'))
                storePassword System.getenv('CADENZA_UPLOAD_STORE_PASSWORD')
                keyAlias System.getenv('CADENZA_UPLOAD_KEY_ALIAS')
                keyPassword System.getenv('CADENZA_UPLOAD_KEY_PASSWORD')
            }
        }`;

const MARK = "// cadenza: release signing";

/** setReleaseSigning adds a release signing config and uses it for release builds. */
function setReleaseSigning(gradle) {
  if (gradle.includes(MARK)) return gradle;
  const configs = /signingConfigs \{\n/;
  if (!configs.test(gradle)) throw new Error("app/build.gradle has no signingConfigs block");
  let out = gradle.replace(configs, (m) => m + `        ${MARK}${RELEASE_CONFIG}\n`);
  const release = /(buildTypes \{[\s\S]*?release \{[\s\S]*?)signingConfig signingConfigs\.debug/;
  if (!release.test(out)) throw new Error("app/build.gradle has no release build type using the debug key");
  out = out.replace(release, "$1signingConfig signingConfigs.release");
  return out;
}

module.exports = (config) =>
  withAppBuildGradle(config, (c) => {
    c.modResults.contents = setReleaseSigning(c.modResults.contents);
    return c;
  });
module.exports.setReleaseSigning = setReleaseSigning;
