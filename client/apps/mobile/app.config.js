// Expo reads app.json, then this file. CI sets the version for each build:
//   CADENZA_VERSION_NAME  shown to users, e.g. "0.1.5" (from the git tag)
//   CADENZA_VERSION_CODE  a whole number that must grow with every upload to Google Play
//                         and TestFlight (Android versionCode, iOS buildNumber)
//   CADENZA_CANDIDATE     the candidate, e.g. "0.4.0-rc.1", when CADENZA_VERSION_NAME can't say so (iOS)
// and, for your own build of the app, the domain whose links open it:
//   CADENZA_LINK_HOST     default cadenza.mutex.solutions (App Links, Universal Links, passkeys)
// and, for the official Android builds, the Firebase client file that lets the app
// get a push token (CI writes it from the ANDROID_GOOGLE_SERVICES_JSON secret):
//   CADENZA_GOOGLE_SERVICES_FILE  path to google-services.json; unset builds have no push
// and, for builds that must never fetch an over-the-air update (the e2e test):
//   CADENZA_UPDATES=off           turns expo-updates off; the app runs only its built-in bundle
// and, for the development app, which installs beside the official one:
//   CADENZA_APP_VARIANT=dev       its own app id, name, icon and cadenza-dev:// links; no web links, updates or push
// Local builds keep the values in app.json.
// Every build and every over-the-air update also carries the commit it is made from: extra.commit.

const DEFAULT_LINK_HOST = "cadenza.mutex.solutions";

/** Paths on the link domain that open the app: artifacts, public and shared pages, sign-in returns. */
const LINK_PATHS = ["/a/", "/p/", "/s/", "/app/"];

/**
 * A build between releases (0.3.4-dev.35) takes no updates made for released builds. Nor does a candidate of a minor's
 * first release (0.4.0-rc.1): the native side may still change before 0.4.0. It gets a runtime version of its own.
 */
function ownRuntime(build, runtime) {
  const [release, suffix] = (build ?? "").split(/-(.*)/);
  return suffix && (suffix.startsWith("dev.") || release === runtime) ? { runtimeVersion: build } : {};
}

function withVersion(config, env) {
  const name = env.CADENZA_VERSION_NAME;
  const code = env.CADENZA_VERSION_CODE;
  if (code !== undefined && !/^[1-9][0-9]{0,9}$/.test(code)) {
    throw new Error(`CADENZA_VERSION_CODE must be a positive whole number, got "${code}"`);
  }
  return {
    ...config,
    version: name || config.version,
    ...ownRuntime(env.CADENZA_CANDIDATE || name, config.runtimeVersion),
    android: { ...config.android, versionCode: code ? Number(code) : (config.android?.versionCode ?? 1) },
    ios: { ...config.ios, buildNumber: code || config.ios?.buildNumber || "1" },
  };
}

/** The commit checked out here, for Settings → About; none outside a git checkout. */
function checkedOut() {
  try {
    const git = require("node:child_process").execFileSync("git", ["rev-parse", "HEAD"], {
      cwd: __dirname,
      stdio: ["ignore", "pipe", "ignore"],
    });
    return git.toString().trim();
  } catch {
    return undefined;
  }
}

/** withCommit names the commit in extra, where Constants.expoConfig has it. It stays out of the native projects, so updates still fit. */
function withCommit(config, commit) {
  return commit ? { ...config, extra: { ...config.extra, commit } } : config;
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

/** withUpdates turns over-the-air updates off when CADENZA_UPDATES=off. */
function withUpdates(config, env) {
  const v = env.CADENZA_UPDATES;
  if (v === undefined || v === "" || v === "on") return config;
  if (v !== "off") throw new Error(`CADENZA_UPDATES must be "on" or "off", got "${v}"`);
  return { ...config, updates: { ...config.updates, enabled: false } };
}

/** What the development app changes in the options of app.json's plugins. */
const DEV_PLUGIN_OPTIONS = {
  "expo-notifications": { enableRemoteNotifications: false },
  "expo-share-intent": { iosShareExtensionName: "Cadenza Dev Share" },
};

/** withVariant turns the build into the development app when CADENZA_APP_VARIANT=dev. It goes last: it takes out what the others add. */
function withVariant(config, env) {
  const v = env.CADENZA_APP_VARIANT;
  if (v === undefined || v === "") return config;
  if (v !== "dev") throw new Error(`CADENZA_APP_VARIANT must be "dev" or unset, got "${v}"`);
  const { intentFilters: _links, googleServicesFile: _push, ...android } = config.android ?? {};
  const { associatedDomains: _domains, infoPlist = {}, ...ios } = config.ios ?? {};
  const { UIBackgroundModes: _modes, ...plist } = infoPlist;
  const id = "solutions.mutex.cadenza.dev";
  return {
    ...config,
    name: "Cadenza Dev",
    scheme: "cadenza-dev",
    icon: "./assets/images/icon-dev.png",
    updates: { enabled: false },
    android: {
      ...android,
      package: id,
      adaptiveIcon: { foregroundImage: "./assets/images/adaptive-icon-dev.png", backgroundColor: "#241506" },
    },
    ios: { ...ios, bundleIdentifier: id, infoPlist: plist },
    plugins: (config.plugins ?? []).map((p) => {
      const [name, options] = Array.isArray(p) ? p : [p];
      const change = DEV_PLUGIN_OPTIONS[name];
      return change ? [name, { ...options, ...change }] : p;
    }),
  };
}

module.exports = ({ config }) => {
  const env = process.env;
  return withCommit(withVariant(withUpdates(withGoogleServices(withLinks(withVersion(config, env), env), env), env), env), checkedOut());
};
module.exports.withVersion = withVersion;
module.exports.withCommit = withCommit;
module.exports.withLinks = withLinks;
module.exports.withGoogleServices = withGoogleServices;
module.exports.withUpdates = withUpdates;
module.exports.withVariant = withVariant;
module.exports.LINK_PATHS = LINK_PATHS;
