import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { applyTextSize, textSizePref } from "../../../app/prefs.ts";
import { TextSizeSection } from "../TextSizeSection.tsx";

afterEach(() => {
  textSizePref.set("m");
  applyTextSize("m");
});

describe("Settings → Text size", () => {
  it("picks Small, Default or Large and puts it on the page at once", () => {
    render(<TextSizeSection />);
    const group = screen.getByRole("radiogroup", { name: "Text size" });
    expect(screen.getByRole("radio", { name: "Default" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Large" }));
    expect(document.documentElement.dataset.textSize).toBe("l");
    expect(screen.getByRole("radio", { name: "Large" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Default" }));
    expect(document.documentElement.dataset.textSize).toBeUndefined();
    expect(group).toBeTruthy();
  });
});
