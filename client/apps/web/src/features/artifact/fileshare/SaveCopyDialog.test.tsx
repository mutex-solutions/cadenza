import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { storesPicture } from "../../../app/drawnPictures.ts";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import styles from "../artifact.css?inline";
import { SaveCopyDialog } from "./SaveCopyDialog.tsx";

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe("Save a copy", () => {
  it("wraps a long destination inside the hint", () => {
    const sheet = document.createElement("style");
    sheet.textContent = styles;
    document.head.append(sheet);
    try {
      const { services } = makeServices({});
      services.sources.full.rename("home", "gardenstudio.example.test");
      renderWith(<SaveCopyDialog id="t_1" title="Plan" onClose={vi.fn()} />, services);
      expect(getComputedStyle(screen.getByText(/saved to gardenstudio\.example\.test/)).overflowWrap).toBe("anywhere");
    } finally {
      sheet.remove();
    }
  });

  it("exports from the source, uploads here, and opens the frozen copy, which keeps where it came from", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/artifacts/t_1/export": () => ({ body: { url: "https://work.example/f/x", file: { name: "plan.cadenza" } } }),
      "POST /api/v1/artifact-files/open": () => ({ body: { status: "opened", artifact_id: "t_9" } }),
    });
    const upload = vi.spyOn(services, "upload").mockResolvedValue([{ sha256: "abc", name: "plan.cadenza", size: 2, type: "" } as never]);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("PK")),
    );
    const close = vi.fn();
    services.sources.full.rename("home", "Studio");
    services.source = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
    renderWith(<SaveCopyDialog id="t_1" title="Plan" onClose={close} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(close).toHaveBeenCalled());
    expect(services.toaster.getState()?.text).toBe("Saved a copy to Studio");
    expect(upload).toHaveBeenCalledTimes(1);
    expect(f.of("POST", "/api/v1/artifact-files/open")[0]?.body).toEqual({
      file: { sha256: "abc", name: "plan.cadenza", size: 2, type: "" },
      accept: true,
      source: "https://work.example",
    });
    expect(location.pathname).toBe("/a/t_9");
  });

  it.each(["http://127.0.0.1:9000/x", `${location.origin}/api/v1/me`])("fetches nothing from %s for another source", async (url) => {
    const { services } = makeServices({ "POST /api/v1/artifacts/t_1/export": () => ({ body: { url, file: { name: "plan.cadenza" } } }) });
    const upload = vi.spyOn(services, "upload");
    const fetch = vi.fn(async () => new Response("PK"));
    vi.stubGlobal("fetch", fetch);
    services.source = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
    renderWith(<SaveCopyDialog id="t_1" title="Plan" onClose={vi.fn()} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText(/The copy couldn't be downloaded/)).toBeTruthy();
    expect(fetch).not.toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
  });

  it("says so when the copy's download never ends, and uploads nothing", async () => {
    const { services } = makeServices({
      "POST /api/v1/artifacts/t_1/export": () => ({ body: { url: "https://work.example/f/x", file: { name: "plan.cadenza" } } }),
    });
    const upload = vi.spyOn(services, "upload");
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(new ReadableStream())),
    );
    renderWith(<SaveCopyDialog id="t_1" title="Plan" onClose={vi.fn()} />, services);
    vi.useFakeTimers();
    try {
      fireEvent.click(screen.getByRole("button", { name: "Save" }));
      await act(() => vi.advanceTimersByTimeAsync(10 * 60_000));
      expect(screen.getByText(/The copy couldn't be downloaded/)).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
    expect(upload).not.toHaveBeenCalled();
  });

  it("waits for a drawing's picture that is on its way", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/export": () => ({ status: 503 }) });
    const picture = Promise.withResolvers<void>();
    storesPicture(picture.promise);
    renderWith(<SaveCopyDialog id="t_1" title="Plan" onClose={vi.fn()} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await act(async () => void (await new Promise((done) => setTimeout(done))));
    expect(f.of("POST", "/api/v1/artifacts/t_1/export")).toHaveLength(0);
    picture.resolve();
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/export")).toHaveLength(1));
  });
});
