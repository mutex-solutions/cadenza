import { describe, expect, it } from "vitest";
import app from "../../app.json";
import { MONO_FAMILY, SANS_FAMILY } from "./monoFont";

interface FontPlugin {
  ios: { fonts: string[] };
  android: { fonts: { fontFamily: string; fontDefinitions: { path: string; weight: number }[] }[] };
}

function fontPlugin(): FontPlugin {
  const entry = (app.expo.plugins as unknown[]).find((p) => Array.isArray(p) && p[0] === "expo-font") as [string, FontPlugin] | undefined;
  if (!entry) throw new Error("app.json has no expo-font plugin");
  return entry[1];
}

describe("bundled fonts", () => {
  it("embeds Geist Mono and Geist on Android under the family names the styles use, in 400 to 700", () => {
    const families = fontPlugin().android.fonts;
    expect(families.map((f) => f.fontFamily)).toEqual([MONO_FAMILY, SANS_FAMILY]);
    for (const f of families) expect(f.fontDefinitions.map((d) => d.weight)).toEqual([400, 500, 600, 700]);
  });

  it("ships the same files on iOS, whose family names come from the files themselves", () => {
    const plugin = fontPlugin();
    const paths = plugin.android.fonts.flatMap((f) => f.fontDefinitions.map((d) => d.path));
    expect(plugin.ios.fonts).toEqual(paths);
    expect(paths[0]).toBe("./assets/fonts/GeistMono_400Regular.ttf");
  });
});
