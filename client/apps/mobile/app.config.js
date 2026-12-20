// Expo reads app.json, then this file. CI sets the version for each build:
//   CADENZA_VERSION_NAME  shown to users, e.g. "0.1.5" (from the git tag)
//   CADENZA_VERSION_CODE  a whole number that must grow with every upload to Google Play
//                         and TestFlight (Android versionCode, iOS buildNumber)
// and, for your own build of the app, the domain whose links open it:
//   CADENZA_LINK_HOST     default cadenza.mutex.solutions (App Links, Universal Links, passkeys)
// and, for the official Android builds, the Firebase client file that lets the app
// get a push token (CI writes it from the ANDROID_GOOGLE_SERVICES_JSON secret):
//   CADENZA_GOOGLE_SERVICES_FILE  path to google-services.json; unset builds have no push
// Local builds keep the values in app.json.

/** The domain whose links open the official app (ADR-0013). */
const DEFAULT_LINK_HOST = "cadenza.mutex.solutions";

/** Paths on the link domain that open the app: artifacts, public and shared pages, sign-in returns. */
const LINK_PATHS = ["/a/", "/p/", "/s/", "/app/"];

function withVersion(config, env) {
  const name = env.CADENZA_VERSION_NAME;
  const code = env.CADENZA_VERSION_CODE;
  if (code !== undefined && !/^[1-9][0-9]{0,9}$/.test(code)) {
    throw new Error(`CADENZA_VERSION_CODE must be a positive whole number, got "${code}"`);
  }
  return {
    ...config,
    version: name || config.version,
    android: { ...config.android, versionCode: code ? Number(code) : (config.android?.versionCode ?? 1) },
    ios: { ...config.ios, buildNumber: code || config.ios?.buildNumber || "1" },
  };
}

/** withLinks makes links on the link domain open the app: verified App Links on Android, Universal Links and passkeys on iOS. */
function withLinks(config, env) {
  const host = env.CADENZA_LINK_HOST || DEFAULT_LINK_HOST;
  if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/.test(host)) {
    throw new Error(`CADENZA_LINK_HOST must be a domain name like cadenza.example.com, got "${host}"`);
  }
  const appLinks = {
    action: "VIEW",
    autoVerify: true,
    data: LINK_PATHS.map((pathPrefix) => ({ scheme: "https", host, pathPrefix })),
    category: ["BROWSABLE", "DEFAULT"],
  };
  return {
    ...config,
    android: { ...config.android, intentFilters: [...(config.android?.intentFilters ?? []), appLinks] },
    ios: { ...config.ios, associatedDomains: [`applinks:${host}`, `webcredentials:${host}`] },
  };
}

/** withGoogleServices adds the Firebase client file to an Android build when CI gives one, so FCM can issue a push token. */
function withGoogleServices(config, env, exists = require("node:fs").existsSync) {
  const file = env.CADENZA_GOOGLE_SERVICES_FILE;
  if (!file) return config;
  if (!exists(file)) throw new Error(`CADENZA_GOOGLE_SERVICES_FILE points to a missing file: ${file}`);
  return { ...config, android: { ...config.android, googleServicesFile: file } };
}

module.exports = ({ config }) =>
  withGoogleServices(withLinks(withVersion(config, process.env), process.env), process.env);
module.exports.withVersion = withVersion;
module.exports.withLinks = withLinks;
module.exports.withGoogleServices = withGoogleServices;
module.exports.LINK_PATHS = LINK_PATHS;
