import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { singleKeysPref } from "../../../app/prefs.ts";
import { KeyboardSection } from "../KeyboardSection.tsx";

afterEach(() => singleKeysPref.set(true));

describe("Settings → Keyboard", () => {
  it("turns single-key shortcuts off and on", () => {
    render(<KeyboardSection />);
    const sw = screen.getByRole("switch", { name: "Single-key shortcuts" });
    expect(sw.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(sw);
    expect(singleKeysPref.get()).toBe(false);
    expect(sw.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("button", { name: "All keys" })).toBeTruthy();
  });
});
