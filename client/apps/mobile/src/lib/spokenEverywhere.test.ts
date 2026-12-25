// iOS has no live regions: every one in the app goes through ui/spoken.tsx, or VoiceOver stays silent.
import { describe, expect, it } from "vitest";

// Vitest reads every screen file (not tests) as text.
const FILES = import.meta.glob(["../**/*.tsx", "../../App.tsx", "!../**/*.test.tsx", "!../test/**"], {
  query: "?raw",
  import: "default",
  eager: true,
});

describe("live regions", () => {
  it("are all said on an iPhone too", () => {
    const files = Object.entries(FILES).filter(([path]) => !path.endsWith("/ui/spoken.tsx"));
    expect(files.length).toBeGreaterThan(50);
    const lines = files.filter(([, text]) => /<Text\b[^>]*accessibilityLiveRegion/.test(text)).map(([path]) => path);
    expect(lines, "use LiveText").toEqual([]);
    const boxes = files.filter(([, text]) => text.includes("accessibilityLiveRegion") && !text.includes("useSpokenOnIOS("));
    expect(
      boxes.map(([path]) => path),
      "call useSpokenOnIOS",
    ).toEqual([]);
  });
});
