import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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
  it("always offers file upload, and the camera on a touch screen (MP-6)", () => {
    pointer(true);
    render(<AddMenu />);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    expect(screen.getByRole("menuitem", { name: /Upload files/ })).toBeTruthy();
    const click = vi.spyOn(HTMLInputElement.prototype, "click").mockImplementation(() => {});
    fireEvent.click(screen.getByRole("menuitem", { name: /Take a photo or video/ }));
    const input = click.mock.contexts[0] as HTMLInputElement;
    expect(input.accept).toBe("image/*,video/*");
    expect(input.getAttribute("capture")).toBe("environment");
  });

  it("leaves the camera out with a mouse", () => {
    pointer(false);
    render(<AddMenu />);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    expect(screen.getByRole("menuitem", { name: /Upload files/ })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /Take a photo/ })).toBeNull();
  });
});
