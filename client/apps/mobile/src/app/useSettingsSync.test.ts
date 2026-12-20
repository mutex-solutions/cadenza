import { describe, expect, it } from "@jest/globals";
import { appearanceValues, sourcesValues } from "./useSettingsSync";

describe("settings sync values", () => {
  it("names appearance as the web does, and sends sources without tokens", () => {
    expect(appearanceValues("dark", { style: "terminal", scheme: "cadenza", font: "geist", textSize: "l" })).toEqual({
      appearance: "dark",
      style: "terminal",
      scheme: "cadenza",
      font: "geist",
      textSize: "l",
    });
    expect(sourcesValues([{ url: "https://h", name: "Hosted", id: "h", addedAt: 1 } as never])).toEqual({
      list: [{ url: "https://h", name: "Hosted" }],
    });
  });
});
