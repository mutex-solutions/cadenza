import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AddMenu } from "./AddMenu.tsx";

function pointer(coarse: boolean) {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: coarse && q.includes("coarse"),
    addEventListener() {},
    removeEventListener() {},
  }));
}

afterEach(() => vi.unstubAllGlobals());

describe("Add menu", () => {
  it("always offers file upload, and the camera on a touch screen", async () => {
    pointer(true);
    render(<AddMenu />);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    expect(await screen.findByRole("menuitem", { name: /Upload files/ })).toBeTruthy();
    const click = vi.spyOn(HTMLInputElement.prototype, "click").mockImplementation(() => {});
    fireEvent.click(screen.getByRole("menuitem", { name: /Take a photo or video/ }));
    const input = click.mock.contexts[0] as HTMLInputElement;
    expect(input.accept).toBe("image/*,video/*");
    expect(input.getAttribute("capture")).toBe("environment");
  });

  it("has the focus again after a dialog opened from it closes", async () => {
    renderWith(<AddMenu />, makeServices({}).services);
    const button = screen.getByRole("button", { name: "Add a canvas or files" });
    fireEvent.click(button);
    fireEvent.click(await screen.findByRole("menuitem", { name: /Open a link/ }));
    const link = await screen.findByRole("textbox", { name: "Link" });
    expect(document.activeElement).toBe(link);
    fireEvent.keyDown(link, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(button);
  });

  it("leaves the camera out with a mouse", async () => {
    pointer(false);
    render(<AddMenu />);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    expect(await screen.findByRole("menuitem", { name: /Upload files/ })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /Take a photo/ })).toBeNull();
  });
});
