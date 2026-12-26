import { describe, expect, it } from "vitest";
import appConfig from "../../app.config.js";
import appJson from "../../app.json";
import signing from "../../plugins/release-signing.js";
import { HOSTED_LINK_HOST, HOSTED_URL } from "@cadenza/app-state";
import { S } from "@cadenza/strings";

const GRADLE = `android {
    signingConfigs {
        debug {
            storeFile file('debug.keystore')
        }
    }
    buildTypes {
        debug {
            signingConfig signingConfigs.debug
        }
        release {
            // Caution!
            signingConfig signingConfigs.debug
            minifyEnabled false
        }
    }
}`;

describe("release signing plugin", () => {
  it("adds a release config from CI variables and never falls back to the debug key", () => {
    const out = signing.setReleaseSigning(GRADLE);
    expect(out).toContain("System.getenv('CADENZA_UPLOAD_STORE_FILE')");
    expect(out).toContain("keyAlias System.getenv('CADENZA_UPLOAD_KEY_ALIAS')");
    expect(out).toContain(
      "signingConfig System.getenv('CADENZA_ALLOW_DEBUG_SIGNING') == '1' ? signingConfigs.debug : signingConfigs.release",
    );
    expect(out).not.toContain("System.getenv('CADENZA_UPLOAD_STORE_FILE') ? signingConfigs.release : signingConfigs.debug");
    for (const name of [
      "CADENZA_UPLOAD_STORE_FILE",
      "CADENZA_UPLOAD_STORE_PASSWORD",
      "CADENZA_UPLOAD_KEY_ALIAS",
      "CADENZA_UPLOAD_KEY_PASSWORD",
    ]) {
      expect(out).toContain(`'${name}'`);
    }
    expect(out).toContain("GradleException");
    expect(out).toContain("CADENZA_ALLOW_DEBUG_SIGNING");
    expect(out).toMatch(/debug \{\n\s+signingConfig signingConfigs\.debug/);
    expect(signing.setReleaseSigning(out)).toBe(out); // running prebuild twice changes nothing
  });

  it("asks for the upload key everywhere but on EAS, which signs with its own, and in a debug-signed test build", () => {
    const out = signing.setReleaseSigning(GRADLE);
    const guard = /if \(([^\n]*)\) \{\s+def missing = [\s\S]*?throw new GradleException/.exec(out)?.[1];
    expect(guard).toBe("System.getenv('CADENZA_ALLOW_DEBUG_SIGNING') != '1' && System.getenv('EAS_BUILD') != 'true'");
  });

  it("fails loudly on an unexpected build.gradle", () => {
    expect(() => signing.setReleaseSigning("android {}")).toThrow(/signingConfigs/);
    expect(() => signing.setReleaseSigning("signingConfigs {\n}")).toThrow(/release build type/);
  });
});

describe("app.config version", () => {
  const base = { version: "0.1.0", android: { package: "solutions.mutex.cadenza" } };
  it("keeps app.json values for local builds", () => {
    expect(appConfig.withVersion(base, {})).toMatchObject({
      version: "0.1.0",
      android: { versionCode: 1, package: "solutions.mutex.cadenza" },
    });
  });
  it("takes the version name and code from CI", () => {
    const c = appConfig.withVersion(base, { CADENZA_VERSION_NAME: "0.1.5", CADENZA_VERSION_CODE: "1000042" });
    expect(c).toMatchObject({ version: "0.1.5", android: { versionCode: 1000042, package: "solutions.mutex.cadenza" } });
  });
  it("gives builds that are no release a runtime of their own, so they take no updates", () => {
    const runtime = (env: Record<string, string>) => appConfig.withVersion({ ...base, runtimeVersion: "0.1.0" }, env).runtimeVersion;
    expect(runtime({ CADENZA_VERSION_NAME: "0.1.5-dev.7" })).toBe("0.1.5-dev.7");
    expect(runtime({ CADENZA_VERSION_NAME: "0.1.0-rc.1" })).toBe("0.1.0-rc.1"); // before the minor's first release
    expect(runtime({ CADENZA_VERSION_NAME: "0.1.0", CADENZA_CANDIDATE: "0.1.0-rc.1" })).toBe("0.1.0-rc.1");
    expect(runtime({ CADENZA_VERSION_NAME: "0.1.5-rc.1" })).toBe("0.1.0"); // before a patch
    expect(runtime({ CADENZA_VERSION_NAME: "0.1.5" })).toBe("0.1.0");
  });
  it("refuses a version code that is not a positive whole number", () => {
    for (const bad of ["0", "-1", "1.5", "abc", "12345678901"]) {
      expect(() => appConfig.withVersion(base, { CADENZA_VERSION_CODE: bad })).toThrow(/positive whole number/);
    }
  });
  it("gives iOS the same growing build number, so TestFlight accepts each upload", () => {
    expect(appConfig.withVersion(base, { CADENZA_VERSION_CODE: "1000042" }).ios?.buildNumber).toBe("1000042");
    expect(appConfig.withVersion(base, {}).ios?.buildNumber).toBe("1");
  });
});

describe("app.config commit", () => {
  it("names the commit without losing what extra has, and says nothing when there is none", () => {
    expect(appConfig.withCommit({ extra: { a: 1 } }, "abc").extra).toEqual({ a: 1, commit: "abc" });
    expect(appConfig.withCommit({ version: "0.1.0" }, undefined)).toEqual({ version: "0.1.0" });
  });
  it("is in every config made in a checkout, also the one an update carries", () => {
    expect(appConfig({ config: { version: "0.1.0" } }).extra?.commit).toMatch(/^[0-9a-f]{40}$/);
  });
});

describe("app.config links", () => {
  it("opens cadenza.mutex.solutions links in the app by default (verified App Links, Universal Links, passkeys)", () => {
    const c = appConfig.withLinks({ android: { package: "solutions.mutex.cadenza" } }, {});
    expect(c.ios?.associatedDomains).toEqual(["applinks:cadenza.mutex.solutions", "webcredentials:cadenza.mutex.solutions"]);
    const filter = c.android?.intentFilters?.[0] as { autoVerify: boolean; data: { host: string; pathPrefix: string }[] };
    expect(filter.autoVerify).toBe(true);
    expect(filter.data.map((d) => d.pathPrefix)).toEqual(appConfig.LINK_PATHS);
    expect(new Set(filter.data.map((d) => d.host))).toEqual(new Set(["cadenza.mutex.solutions"]));
  });
  it("links to the same host the app knows the hosted service by, and says so on Welcome", () => {
    expect(appConfig.withLinks({}, {}).ios?.associatedDomains).toEqual([
      `applinks:${HOSTED_LINK_HOST}`,
      `webcredentials:${HOSTED_LINK_HOST}`,
    ]);
    expect(HOSTED_URL).toBe(`https://${HOSTED_LINK_HOST}`);
    expect(S.onboarding.hosted).toBe("Sign in to Cadenza Hosted");
    expect(S.onboarding.hostedHint).toContain(HOSTED_LINK_HOST);
  });
  it("takes your own domain for your own build", () => {
    const c = appConfig.withLinks({}, { CADENZA_LINK_HOST: "cadenza.example.com" });
    expect(c.ios?.associatedDomains?.[0]).toBe("applinks:cadenza.example.com");
  });
  it("refuses something that is not a domain name", () => {
    for (const bad of ["https://x.com", "x", "a b.com", "-x.com"]) {
      expect(() => appConfig.withLinks({}, { CADENZA_LINK_HOST: bad })).toThrow(/domain name/);
    }
  });
});

describe("app.config google services", () => {
  it("leaves the config alone without a file", () => {
    const base = { android: { package: "solutions.mutex.cadenza" } };
    expect(appConfig.withGoogleServices(base, {})).toBe(base);
  });

  it("adds the file CI wrote", () => {
    const c = appConfig.withGoogleServices(
      { android: { package: "solutions.mutex.cadenza" } },
      { CADENZA_GOOGLE_SERVICES_FILE: "/tmp/g.json" },
      () => true,
    );
    expect(c.android).toEqual({ package: "solutions.mutex.cadenza", googleServicesFile: "/tmp/g.json" });
  });

  it("refuses a path with no file", () => {
    expect(() => appConfig.withGoogleServices({}, { CADENZA_GOOGLE_SERVICES_FILE: "/nope.json" }, () => false)).toThrow(/missing file/);
  });
});

describe("app.config over-the-air updates", () => {
  const base = { updates: { enabled: true, url: "https://updates.mutex.solutions/manifest" } };
  it("keeps updates on by default", () => {
    expect(appConfig.withUpdates(base, {})).toBe(base);
    expect(appConfig.withUpdates(base, { CADENZA_UPDATES: "on" })).toBe(base);
  });

  it("turns them off for builds that must run only their own bundle", () => {
    expect(appConfig.withUpdates(base, { CADENZA_UPDATES: "off" }).updates).toEqual({
      enabled: false,
      url: "https://updates.mutex.solutions/manifest",
    });
  });

  it("refuses a value it does not know", () => {
    expect(() => appConfig.withUpdates(base, { CADENZA_UPDATES: "false" })).toThrow(/on" or "off/);
  });
});

describe("app.config development app", () => {
  const official = (env = {}) => appConfig.withUpdates(appConfig.withLinks(appConfig.withVersion(appJson.expo, env), env), env);
  const dev = appConfig.withVariant(official(), { CADENZA_APP_VARIANT: "dev" });

  it("leaves the official app alone without the variable", () => {
    const c = official();
    expect(appConfig.withVariant(c, {})).toBe(c);
    expect(appConfig.withVariant(c, { CADENZA_APP_VARIANT: "" })).toBe(c);
  });

  it("installs beside the official app: its own ids, name, icon and links", () => {
    expect(dev).toMatchObject({
      name: "Cadenza Dev",
      scheme: "cadenza-dev",
      icon: "./assets/images/icon-dev.png",
      android: {
        package: "solutions.mutex.cadenza.dev",
        adaptiveIcon: { foregroundImage: "./assets/images/adaptive-icon-dev.png" },
      },
      ios: { bundleIdentifier: "solutions.mutex.cadenza.dev", supportsTablet: true },
    });
  });

  it("takes no web links and no over-the-air updates", () => {
    expect(dev.android).not.toHaveProperty("intentFilters");
    expect(dev.ios).not.toHaveProperty("associatedDomains");
    expect(dev.updates).toEqual({ enabled: false });
  });

  it("has no push, even when a Firebase file is given", () => {
    const c = appConfig.withVariant({ ...official(), android: { googleServicesFile: "/tmp/g.json" } }, { CADENZA_APP_VARIANT: "dev" });
    expect(c.android).not.toHaveProperty("googleServicesFile");
    expect(dev.ios?.infoPlist).not.toHaveProperty("UIBackgroundModes");
    expect(dev.ios?.infoPlist).toHaveProperty("NSLocalNetworkUsageDescription");
    expect(dev.plugins).toContainEqual([
      "expo-notifications",
      expect.objectContaining({ defaultChannel: "default", enableRemoteNotifications: false }),
    ]);
  });

  it("keeps every plugin, and names its share extension", () => {
    const names = (plugins: unknown) => (plugins as unknown[]).map((p) => (Array.isArray(p) ? p[0] : p));
    expect(names(dev.plugins)).toEqual(names(appJson.expo.plugins));
    const share = (dev.plugins as unknown[][]).find((p) => p[0] === "expo-share-intent");
    expect(share?.[1]).toMatchObject({ iosShareExtensionName: "Cadenza Dev Share", androidIntentFilters: ["text/*", "*/*"] });
  });

  it("refuses a variant it does not know", () => {
    expect(() => appConfig.withVariant({}, { CADENZA_APP_VARIANT: "beta" })).toThrow(/"dev" or unset/);
  });
});
