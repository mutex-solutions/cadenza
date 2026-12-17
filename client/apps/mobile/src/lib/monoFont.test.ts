import { describe, expect, it } from "vitest";
import app from "../../app.json";
import { MONO_FAMILY } from "./monoFont";

interface FontPlugin {
  ios: { fonts: string[] };
  android: { fonts: { fontFamily: string; fontDefinitions: { path: string; weight: number }[] }[] };
}

function fontPlugin(): FontPlugin {
  const entry = (app.expo.plugins as unknown[]).find((p) => Array.isArray(p) && p[0] === "expo-font") as [string, FontPlugin] | undefined;
  if (!entry) throw new Error("app.json has no expo-font plugin");
  return entry[1];
}

describe("bundled monospace", () => {
  it("is embedded on Android under the family name the styles use, in the regular and bold weights", () => {
    const [family] = fontPlugin().android.fonts;
    expect(family!.fontFamily).toBe(MONO_FAMILY);
    expect(family!.fontDefinitions.map((d) => d.weight)).toEqual([400, 700]);
  });

  it("ships the same Geist Mono files on iOS, whose family name comes from the files themselves", () => {
    const plugin = fontPlugin();
    const paths = plugin.android.fonts[0]!.fontDefinitions.map((d) => d.path);
    expect(plugin.ios.fonts).toEqual(paths);
    expect(paths).toEqual(["./assets/fonts/GeistMono_400Regular.ttf", "./assets/fonts/GeistMono_700Bold.ttf"]);
  });
});
