import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { speaks } from "../../app/test/spoken.ts";
import { LinkRow } from "./LinkRow.tsx";

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", { value, configurable: true });
}

afterEach(() => Reflect.deleteProperty(document, "execCommand"));

describe("LinkRow", () => {
  it("copies the link", async () => {
    const writeText = vi.fn(async () => {});
    setClipboard({ writeText });
    render(<LinkRow link="https://c.test/a/t_1" />);
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    expect(writeText).toHaveBeenCalledWith("https://c.test/a/t_1");
  });
  it("says Copied in a line that was there before, so a screen reader hears it", async () => {
    setClipboard({ writeText: async () => {} });
    render(<LinkRow link="https://c.test/a/t_1" />);
    const line = screen.getByRole("status");
    expect(line.textContent).toBe("");
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(line.textContent).toBe("Copied"));
    const again = async () => act(async () => void fireEvent.click(screen.getByRole("button", { name: "Copied" })));
    expect(await speaks(line, again)).toBe(true);
    expect(line.textContent).toBe("Copied");
  });
  it("copies on a plain-HTTP page, where the browser has no Clipboard API", async () => {
    setClipboard(undefined);
    Object.defineProperty(document, "execCommand", { value: vi.fn(() => true), configurable: true });
    render(<LinkRow link="http://192.168.1.5:7380/a/t_1" />);
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
  });
  it("selects the link and names the keys when the browser can't copy", async () => {
    setClipboard(undefined);
    Object.defineProperty(document, "execCommand", { value: vi.fn(() => false), configurable: true });
    render(<LinkRow link="http://192.168.1.5:7380/a/t_1" label="Link on Home" />);
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/^The link is selected\. Press (Ctrl\+|⌘)C to copy\.$/));
    const field = screen.getByRole("textbox", { name: "Link on Home" }) as HTMLInputElement;
    expect(document.activeElement).toBe(field);
    expect(field.selectionEnd).toBe(field.value.length);
  });
});
