import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Icon, Logo } from "../components/Icon.tsx";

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
    expect(svg.getAttribute("width")).toBe("16");
  });

  it("takes a size", () => {
    const { container } = render(<Icon name="back" size={20} />);
    expect(container.querySelector("svg")!.getAttribute("height")).toBe("20");
  });
});

describe("Logo", () => {
  it("draws the ring and the dot, hidden from screen readers", () => {
    const { container } = render(<Logo size={28} />);
    const svg = container.querySelector("svg.logo")!;
    expect(svg.getAttribute("aria-hidden")).toBe("true");
    expect(svg.querySelectorAll("circle")).toHaveLength(2);
    expect(svg.getAttribute("width")).toBe("28");
  });
});
