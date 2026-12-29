import { afterAll, expect, it, vi } from "vitest";
import { THEME_ATTRS } from "@cadenza/tokens/look";

afterAll(() => vi.unstubAllGlobals());

it("shows the page dark or light as the app says", async () => {
  // As much of a page as its look needs.
  const shown = new Map<string, string>();
  const documentElement = {
    style: {},
    setAttribute: (name: string, value: string) => void shown.set(name, value),
    removeAttribute: (name: string) => void shown.delete(name),
  };
  const page: Partial<Window> = { addEventListener: () => undefined };
  vi.stubGlobal("window", page);
  vi.stubGlobal("document", { documentElement });
  await import("./main.ts");
  for (const mode of ["dark", "light"]) {
    page.CadenzaNoteEditor!.receive({ type: "look", look: { mode, scale: 1 } });
    expect(shown.get(THEME_ATTRS.mode)).toBe(mode);
  }
});
