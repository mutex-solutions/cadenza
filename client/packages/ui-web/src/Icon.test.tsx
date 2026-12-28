import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Icon } from "./Icon.tsx";
import { Logo } from "./Logo.tsx";

describe("Icon", () => {
  it("is hidden from screen readers so the button text names the action", () => {
    render(
      <button>
        <Icon name="camera" />
        Add photo
      </button>,
    );
    const svg = screen.getByRole("button", { name: "Add photo" }).querySelector("svg")!;
    expect(svg.getAttribute("aria-hidden")).toBe("true");
    expect(svg.querySelector("path")!.getAttribute("d")).toBeTruthy();
    expect(svg.getAttribute("width")).toBe("1rem");
  });

  it("takes a size, in rem so it grows with the text", () => {
    const { container } = render(<Icon name="back" size={20} />);
    expect(container.querySelector("svg")!.getAttribute("height")).toBe("1.25rem");
  });
});

describe("Logo", () => {
  it("draws the fermata, an arc over a dot, hidden from screen readers", () => {
    const { container } = render(<Logo size={28} />);
    const svg = container.querySelector("svg.logo")!;
    expect(svg.getAttribute("aria-hidden")).toBe("true");
    expect(svg.querySelectorAll("path")).toHaveLength(1);
    expect(svg.querySelectorAll("circle")).toHaveLength(1);
    expect(svg.getAttribute("width")).toBe("1.75rem");
  });
});
