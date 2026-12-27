import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MarkdownPreview } from "./MarkdownPreview.tsx";

describe("the canvas Preview tab", () => {
  it("shows each typed line as a line, also inside bold and quotes", () => {
    const { container } = render(<MarkdownPreview body={"Mutex Solutions\n**12 Harbour\nRoad**\n> a\n> b"} />);
    expect([...container.querySelectorAll("p, blockquote")].map((el) => el.innerHTML.replace(/<\/?span>/g, ""))).toEqual([
      "Mutex Solutions<br><strong>12 Harbour<br>Road</strong>",
      "a<br>b",
    ]);
  });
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
  it("shows a picture attached a moment ago once the draft is saved, also when the save ends before the first refusal", async () => {
    const files = [{ name: "x.png", type: "image/png", size: 1, sha256: "x" }];
    let stored = false;
    let refuse = () => {};
    const resolveFile = vi.fn(() =>
      stored ? Promise.resolve("/signed/x") : new Promise<string>((_, reject) => (refuse = () => reject(new Error("404")))),
    );
    const at = (saved: boolean) => <MarkdownPreview body="![Image](x.png)" files={files} resolveFile={resolveFile} saved={saved} />;
    const view = render(at(false));
    await act(async () => refuse());
    expect(resolveFile).toHaveBeenCalledTimes(1);
    stored = true;
    view.rerender(at(true));
    expect((await screen.findByRole("img", { name: "Image" })).getAttribute("src")).toBe("/signed/x");
    view.unmount();

    stored = false;
    const late = render(at(false));
    late.rerender(at(true));
    stored = true;
    await act(async () => refuse());
    expect(await screen.findByRole("img", { name: "Image" })).toBeTruthy();
  });
  it("keeps a picture's place while its link is asked for", () => {
    const file = { name: "x.png", type: "image/png", size: 1, sha256: "x", width: 300, height: 200 };
    render(<MarkdownPreview body="![Image](x.png)" files={[file]} resolveFile={() => new Promise(() => undefined)} />);
    const img = screen.getByRole("img", { name: "Image" });
    expect([img.getAttribute("width"), img.getAttribute("height"), img.getAttribute("src")]).toEqual(["300", "200", null]);
    expect(img.style.aspectRatio).toBe("300 / 200");
  });
  it("draws a picture in its own size once it is there, whatever its entry says", async () => {
    const file = { name: "x.png", type: "image/png", size: 1, sha256: "x", width: 300, height: 200 };
    render(<MarkdownPreview body="![Image](x.png)" files={[file]} resolveFile={async () => "/signed/x"} />);
    const img = screen.getByRole("img", { name: "Image" });
    await waitFor(() => expect(img.getAttribute("src")).toBe("/signed/x"));
    expect(img.getAttribute("width")).toBe("300");
    fireEvent.load(img);
    expect(img.hasAttribute("width") || img.hasAttribute("height")).toBe(false);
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
