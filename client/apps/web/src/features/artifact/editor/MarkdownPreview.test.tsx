import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MarkdownPreview } from "./MarkdownPreview.tsx";

describe("the canvas Preview tab", () => {
  it("renders only attached files through signed URLs", async () => {
    const files = [
      { name: "x.png", type: "image/png", size: 1, sha256: "x" },
      { name: "y.pdf", type: "application/pdf", size: 2, sha256: "y" },
    ];
    render(
      <MarkdownPreview
        body={"![Image](x.png)\n\n![Paper](y.pdf)\n\n![Missing](other.png)"}
        files={files}
        resolveFile={async (sha) => `/signed/${sha}`}
      />,
    );
    expect((await screen.findByRole("img", { name: "Image" })).getAttribute("src")).toBe("/signed/x");
    expect((await screen.findByRole("link", { name: "y.pdf" })).getAttribute("href")).toBe("/signed/y");
    expect(screen.getAllByRole("img")).toHaveLength(1);
  });
  it("shows a heading at its own level and a table as a table, as the published artifact does", () => {
    render(<MarkdownPreview body={"# Goal\n\n## Why\n\n| a | b |\n|---|---|\n| 1 | 2 |"} />);
    expect(screen.getByRole("heading", { level: 1, name: "Goal" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Why" })).toBeTruthy();
    expect(screen.getAllByRole("columnheader").map((c) => c.textContent)).toEqual(["a", "b"]);
    expect(screen.getAllByRole("cell").map((c) => c.textContent)).toEqual(["1", "2"]);
    expect(screen.queryByText(/\|/)).toBeNull();
  });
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
