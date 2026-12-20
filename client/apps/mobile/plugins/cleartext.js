// Expo config plugin: allow plain http:// servers in release builds. Self-hosters
// often run Cadenza without HTTPS, and Android blocks cleartext traffic in release
// builds by default. The sign-in screen warns when the address is not https://.
const { withAndroidManifest } = require("expo/config-plugins");

/** setCleartext marks the manifest's <application> as allowing cleartext traffic. */
function setCleartext(manifest) {
  const app = manifest.manifest.application?.[0];
  if (!app) throw new Error("AndroidManifest.xml has no <application>");
  app.$ = { ...app.$, "android:usesCleartextTraffic": "true" };
  return manifest;
}

module.exports = (config) =>
  withAndroidManifest(config, (c) => {
    c.modResults = setCleartext(c.modResults);
    return c;
  });
module.exports.setCleartext = setCleartext;
