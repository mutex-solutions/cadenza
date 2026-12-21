import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { CopyControls } from "./CopyControls.tsx";
import { sent } from "./fixtures.ts";

const words = { status: "", where: "on Mutex", removeAsk: "Remove the copy from Mutex? The link stops working." };

describe("CopyControls", () => {
  it("updates a copy that is behind, keeps it in sync, and removes it", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/copies/sc1/update": () => ({ body: sent() }),
      "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }),
      "DELETE /api/v1/copies/sc1": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(<CopyControls copy={sent({ behind: 2 })} words={words} onChanged={changed} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Update copy" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/update")).toHaveLength(1));
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    expect(screen.getByText("Keep in sync will update this copy to version 3.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(2));
    fireEvent.click(screen.getByRole("button", { name: "Remove copy" }));
    expect(screen.getByText("Remove the copy from Mutex? The link stops working.")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Remove copy" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(3));
  });
  it("cancels turning sync on for a behind copy without calling the server", () => {
    const { services, f } = makeServices({});
    renderWith(<CopyControls copy={sent({ behind: 1 })} words={words} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/Keep in sync will update/)).toBeNull();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
  });
  it("turns sync on at once for a copy that is up to date", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/sync": () => ({ body: sent({ sync: "auto" }) }) });
    renderWith(<CopyControls copy={sent()} words={words} onChanged={() => {}} />, services);
    expect(screen.queryByRole("button", { name: "Update copy" })).toBeNull();
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
  });
  it("turns sync off", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }) });
    renderWith(<CopyControls copy={sent({ sync: "auto", behind: 1 })} words={words} onChanged={() => {}} />, services);
    expect(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: false }));
  });
  it("says why a change did not go through", async () => {
    const { services } = makeServices({
      "POST /api/v1/copies/sc1/update": () => ({
        status: 502,
        body: { error: { kind: "unavailable", message: "Mutex is not answering" } },
      }),
    });
    renderWith(<CopyControls copy={sent({ behind: 1 })} words={words} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Update copy" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Mutex is not answering");
  });
});
