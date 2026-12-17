import { describe, expect, it } from "vitest";
import appJson from "../../app.json";

// Guards the Expo config that the native manifest is generated from.
const app = appJson as unknown as {
  expo: { version?: string; orientation?: string; android: Record<string, unknown>; plugins: unknown[] };
};

describe("app.json", () => {
  it("carries the current release version for local builds (CI overrides it per tag)", () => {
    expect(app.expo.version).toBe("0.2.4");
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
  it("builds for both phones from the same code (ADR-0004)", () => {
    expect(expo.platforms).toEqual(["android", "ios"]);
    expect(expo.ios.bundleIdentifier).toBe("dev.cadenza.app");
  });
  it("answers cadenza:// links (Open in Cadenza, sign-in returns)", () => {
    expect(expo.scheme).toBe("cadenza");
  });
  it("is a share target on both phones", () => {
    expect(expo.plugins.some((p) => Array.isArray(p) && p[0] === "expo-share-intent")).toBe(true);
  });
});
