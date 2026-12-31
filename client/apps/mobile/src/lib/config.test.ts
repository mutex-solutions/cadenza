import { describe, expect, it } from "vitest";
import appJson from "../../app.json";

// Guards the Expo config that the native manifest is generated from.
const app = appJson as unknown as {
  expo: { version?: string; orientation?: string; android: Record<string, unknown>; plugins: unknown[] };
};

describe("app.json", () => {
  it("carries a release version for local builds (CI overrides it per tag)", () => {
    expect(app.expo.version).toMatch(/^\d+\.\d+\.\d+$/);
  });

  it("does not lock the orientation, so tablets and foldables can rotate", () => {
    expect(app.expo.orientation).toBe("default");
  });

  it("keeps the activity resizable (split screen, fold and unfold)", () => {
    expect(app.expo.android.resizeableActivity).not.toBe(false);
  });

  it("keeps the large-screens plugin (fold/unfold and rotation keep the user's place)", () => {
    expect(app.expo.plugins).toContain("./plugins/large-screens.js");
  });

  it("keeps the cleartext plugin for http:// servers", () => {
    expect(app.expo.plugins).toContain("./plugins/cleartext.js");
  });
});

describe("app.json for iOS, links and sharing", () => {
  const expo = appJson.expo as unknown as { scheme: string; platforms: string[]; ios: { bundleIdentifier: string }; plugins: unknown[] };
  it("builds for both phones from the same code", () => {
    expect(expo.platforms).toEqual(["android", "ios"]);
    expect(expo.ios.bundleIdentifier).toBe("solutions.mutex.cadenza");
  });
  it("answers cadenza:// links (Open in Cadenza, sign-in returns)", () => {
    expect(expo.scheme).toBe("cadenza");
  });
  it("declares the app's own and the App Group's UserDefaults, which the share extension writes to", () => {
    expect(appJson.expo.ios.privacyManifests.NSPrivacyAccessedAPITypes).toEqual([
      {
        NSPrivacyAccessedAPIType: "NSPrivacyAccessedAPICategoryUserDefaults",
        NSPrivacyAccessedAPITypeReasons: ["CA92.1", "1C8F.1"],
      },
    ]);
  });
  it("is a share target on both phones", () => {
    expect(expo.plugins.some((p) => Array.isArray(p) && p[0] === "expo-share-intent")).toBe(true);
  });
});

describe("app.json over-the-air updates", () => {
  const expo = appJson.expo as unknown as { runtimeVersion: unknown; updates: Record<string, unknown> };
  it("reaches every store build with the same native side, also of an earlier minor", () => {
    expect(expo.runtimeVersion).toMatch(/^\d+\.\d+\.\d+$/);
    const order = String(expo.runtimeVersion).localeCompare(appJson.expo.version, "en", { numeric: true });
    expect(order, "no later than the app's own version").toBeLessThanOrEqual(0);
  });
  it("checks the update service on launch without delaying the start", () => {
    expect(expo.updates).toMatchObject({
      enabled: true,
      url: "https://updates.mutex.solutions/manifest",
      checkAutomatically: "ON_LOAD",
      fallbackToCacheTimeout: 0,
    });
  });
  it("accepts only updates signed for the committed certificate", () => {
    expect(expo.updates.codeSigningMetadata).toEqual({ keyid: "main", alg: "rsa-v1_5-sha256" });
    expect(expo.updates.codeSigningCertificate).toBe("./certs/updates-certificate.pem");
  });
});
