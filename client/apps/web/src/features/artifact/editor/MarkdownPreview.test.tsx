import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MarkdownPreview } from "./MarkdownPreview.tsx";

describe("the canvas Preview tab (F-8)", () => {
  it("shows a Markdown link as a link that opens in a new tab, and an unsafe one as text", () => {
    render(<MarkdownPreview body={"See [docs](https://mutex.solutions) and [x](javascript:alert)."} />);
    const a = screen.getByRole("link", { name: "docs" });
    expect(a.getAttribute("href")).toBe("https://mutex.solutions");
    expect(a.getAttribute("target")).toBe("_blank");
    expect(a.getAttribute("rel")).toBe("noopener noreferrer");
    expect(screen.queryByRole("link", { name: "x" })).toBeNull();
    expect(screen.queryByText(/\]\(/)).toBeNull();
  });
});
