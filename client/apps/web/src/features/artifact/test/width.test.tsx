import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { widthPref } from "../width.ts";
import { key, openArtifact } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

afterEach(() => {
  act(() => widthPref.set("normal"));
  localStorage.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.resetModules();
});

const button = () => screen.findByRole("button", { name: /^Width: / });
const column = () => document.querySelector<HTMLElement>(".cz-col")!;

describe("how wide an artifact is", () => {
  it("steps through Normal, Medium and Full with the button, which shows the one you have", async () => {
    openArtifact();
    expect((await button()).textContent).toBe("Normal");
    expect(column().dataset.width).toBeUndefined();
    fireEvent.click(await button());
    expect((await button()).textContent).toBe("Medium");
    expect(column().dataset.width).toBe("medium");
    fireEvent.click(await button());
    expect((await button()).textContent).toBe("Full");
    expect(column().dataset.width).toBe("full");
    fireEvent.click(await button());
    expect((await button()).textContent).toBe("Normal");
    expect(column().dataset.width).toBeUndefined();
  });

  it("steps with shift W and says the new width", async () => {
    openArtifact();
    await button();
    key("W");
    expect(column().dataset.width).toBe("medium");
    expect(screen.getByText("Width: Medium").getAttribute("role")).toBe("status");
    // w alone stays Who can read this.
    key("w");
    expect(column().dataset.width).toBe("medium");
  });

  it("holds for the next artifact and after a reload", async () => {
    openArtifact();
    fireEvent.click(await button());
    cleanup();
    openArtifact();
    await button();
    expect(column().dataset.width).toBe("medium");
    vi.resetModules();
    expect((await import("../width.ts")).widthPref.get()).toBe("medium");
  });

  it("starts at Normal when what the browser kept is no width", async () => {
    localStorage.setItem("cadenza.width", "huge");
    vi.resetModules();
    expect((await import("../width.ts")).widthPref.get()).toBe("normal");
  });

  it("takes over what you chose in another tab, while an artifact is open and when you open one", async () => {
    openArtifact();
    await button();
    const elsewhere = (width: string) => localStorage.setItem("cadenza.width", width);
    elsewhere("full");
    act(() => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.width", newValue: "full" })));
    expect(column().dataset.width).toBe("full");
    cleanup();
    elsewhere("medium");
    openArtifact();
    expect((await button()).textContent).toBe("Medium");
  });

  it("has no button or key while the window has no room beside the sidebar", async () => {
    let around = 700;
    let resized = () => {};
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(() => around);
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(f: () => void) {
          resized = f;
        }
        observe() {}
        disconnect() {}
      },
    );
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByRole("button", { name: /^Width: / })).toBeNull();
    key("W");
    expect(widthPref.get()).toBe("normal");
    around = 1000;
    act(() => resized());
    expect((await button()).textContent).toBe("Normal");
  });

  it("has no button in a phone-width window, and the key does nothing there", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === "(max-width: 40rem)",
      addEventListener() {},
      removeEventListener() {},
    }));
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByRole("button", { name: /^Width: / })).toBeNull();
    key("W");
    expect(widthPref.get()).toBe("normal");
  });
});
