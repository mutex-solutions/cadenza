import { describe, expect, it } from "vitest";
import app from "../../app.json";
import { FONT_PAIRS } from "@cadenza/tokens";
import { FONT_FAMILIES, familiesOf, lookFamilies, MONO_FAMILY, SANS_FAMILY, STYLE_FAMILIES } from "./monoFont";

interface FontPlugin {
  ios: { fonts: string[] };
  android: { fonts: { fontFamily: string; fontDefinitions: { path: string; weight: number }[] }[] };
}

function fontPlugin(): FontPlugin {
  const entry = (app.expo.plugins as unknown[]).find((p) => Array.isArray(p) && p[0] === "expo-font") as [string, FontPlugin] | undefined;
  if (!entry) throw new Error("app.json has no expo-font plugin");
  return entry[1];
}

describe("familiesOf", () => {
  it("gives a pair's families, and Geist for an unknown one", () => {
    expect(familiesOf("plex")).toEqual({ mono: "IBM Plex Mono", sans: "IBM Plex Sans" });
    expect(familiesOf("nope")).toEqual({ mono: "Geist Mono", sans: "Geist" });
    expect(familiesOf(null)).toEqual({ mono: "Geist Mono", sans: "Geist" });
  });
});

describe("lookFamilies", () => {
  it("uses Terminal's pair, or the style's sans for the interface", () => {
    expect(lookFamilies("terminal", "fira")).toEqual({ mono: "Fira Code", sans: "Fira Sans" });
    expect(lookFamilies("studio", "fira")).toEqual({ mono: "Manrope", sans: "Manrope" });
  });
});

describe("bundled fonts", () => {
  it("embeds every font pair's families on Android under the names the styles use, in 400 to 700", () => {
    const families = fontPlugin().android.fonts;
    const wanted = [
      ...new Set([
        ...FONT_PAIRS.flatMap((p) => [FONT_FAMILIES[p.id].mono, FONT_FAMILIES[p.id].sans]),
        ...Object.values(STYLE_FAMILIES).flatMap((f) => [f.mono, f.sans]),
      ]),
    ];
    expect([...families.map((f) => f.fontFamily)].sort()).toEqual([...wanted].sort());
    expect(wanted.slice(0, 2)).toEqual([MONO_FAMILY, SANS_FAMILY]);
    for (const f of families) expect(f.fontDefinitions.map((d) => d.weight)).toEqual([400, 500, 600, 700]);
  });

  it("ships the same files on iOS, whose family names come from the files themselves", () => {
    const plugin = fontPlugin();
    const paths = plugin.android.fonts.flatMap((f) => f.fontDefinitions.map((d) => d.path));
    expect(plugin.ios.fonts).toEqual(paths);
    expect(paths[0]).toBe("./assets/fonts/GeistMono_400Regular.ttf");
  });
});

// The note editor's page is themed by the web's rules, which name variable fonts ("Geist Variable"); the phone hands
// its files under the family and under "<family> Variable". So each pair's first names must be these families.
it("names the families the web theme asks for first, for every font pair", () => {
  const first = (stack: string) => (/^"([^"]+)"/.exec(stack)?.[1] ?? "").replace(/ Variable$/, "");
  for (const pair of FONT_PAIRS) {
    expect({ mono: first(pair.mono), sans: first(pair.prose) }).toEqual(FONT_FAMILIES[pair.id]);
  }
});
