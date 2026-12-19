import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { setLook } from "../../../theme/look.ts";
import { StyleSection } from "../StyleSection.tsx";

afterEach(() => setLook({ style: "terminal", scheme: "cadenza", font: "geist" }));

describe("Settings → Style", () => {
  it("lists the six styles and puts the picked one on the page at once", () => {
    render(<StyleSection />);
    const styles = screen.getByRole("group", { name: "Style" });
    expect([...styles.querySelectorAll("button")].map((b) => b.textContent)).toEqual([
      "Graphite",
      "Red Pencil",
      "Slate",
      "Studio",
      "Terminal",
      "Soft",
    ]);
    expect(screen.getByRole("button", { name: "Terminal" }).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Slate" }));
    expect(document.documentElement.getAttribute("data-style")).toBe("slate");
    expect(screen.getByRole("button", { name: "Slate" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("offers Colours and Font only under Terminal", () => {
    render(<StyleSection />);
    expect(screen.getByRole("group", { name: "Colours" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Nord/ }));
    expect(document.documentElement.getAttribute("data-scheme")).toBe("nord");
    fireEvent.click(screen.getByRole("button", { name: /Fira Code/ }));
    expect(document.documentElement.getAttribute("data-font")).toBe("fira");
    fireEvent.click(screen.getByRole("button", { name: "Studio" }));
    expect(screen.queryByRole("group", { name: "Colours" })).toBeNull();
    expect(screen.queryByRole("group", { name: "Font" })).toBeNull();
  });
});
