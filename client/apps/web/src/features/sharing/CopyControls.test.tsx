import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, press, renderWith } from "../../app/test/helpers.tsx";
import { CopyControls } from "./CopyControls.tsx";
import { sent } from "./fixtures.ts";

const words = { status: "", where: "on Mutex", removeAsk: "Unpublish this from Mutex? The link stops working." };

describe("CopyControls", () => {
  it("does not offer sync for a copy link", () => {
    const { services } = makeServices({});
    renderWith(<CopyControls copy={sent({ audience: "link" })} words={words} onChanged={() => {}} />, services);
    expect(screen.queryByRole("switch")).toBeNull();
  });

  it("says a canvas's copy waits ten quiet minutes, and Update now sends at once", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/update": () => ({ body: sent() }) });
    const waiting = sent({ sync: "auto", waits_until: Date.now() + 600_000 });
    const first = renderWith(<CopyControls copy={waiting} words={words} onChanged={() => {}} />, services);
    expect(screen.getByText("Updates 10 min after the last change.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Update now" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/update")).toHaveLength(1));
    first.unmount();
    renderWith(<CopyControls copy={sent({ sync: "auto" })} words={words} onChanged={() => {}} />, services);
    expect(screen.queryByRole("button", { name: "Update now" })).toBeNull();
    expect(screen.getByText("New versions go to the copy on their own.")).toBeTruthy();
  });

  it("updates a copy that is behind, keeps it up to date, and removes it", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/copies/sc1/update": () => ({ body: sent() }),
      "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }),
      "DELETE /api/v1/copies/sc1": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(<CopyControls copy={sent({ behind: 2 })} words={words} onChanged={changed} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Update to version 3" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/update")).toHaveLength(1));
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex up to date" }));
    expect(screen.getByText("Keep up to date will update this copy to version 3.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(2));
    fireEvent.click(screen.getByRole("button", { name: "Unpublish" }));
    expect(screen.getByText("Unpublish this from Mutex? The link stops working.")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Unpublish" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(3));
  });
  it("asks once more after a double click on Unpublish or Keep up to date: only a new click answers", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }),
      "DELETE /api/v1/copies/sc1": () => ({ body: {} }),
    });
    renderWith(<CopyControls copy={sent({ behind: 2 })} words={words} onChanged={() => {}} />, services);
    press(screen.getByRole("button", { name: "Unpublish" }));
    press(screen.getByRole("button", { name: "Unpublish" }), 2);
    expect(screen.getByRole("group", { name: "Unpublish" })).toBeTruthy();
    // Cancel gives its place to what was there before: that isn't pressed either.
    press(screen.getByRole("button", { name: "Cancel" }));
    press(screen.getByRole("button", { name: "Update to version 3" }), 2);
    press(screen.getByRole("switch"));
    press(screen.getByRole("button", { name: "Turn on" }), 2);
    expect(screen.getByRole("group", { name: "Keep up to date" })).toBeTruthy();
    press(screen.getByRole("button", { name: "Cancel" }));
    expect(f.calls).toHaveLength(0);
    press(screen.getByRole("button", { name: "Unpublish" }));
    press(screen.getByRole("button", { name: "Unpublish" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1));
  });
  it("offers only Remove once its source is not connected any more", () => {
    const { services } = makeServices({});
    renderWith(<CopyControls copy={sent({ behind: 2 })} words={{ ...words, disconnected: true }} onChanged={() => {}} />, services);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Unpublish"]);
    expect(screen.queryByRole("switch")).toBeNull();
  });
  it("offers to try again, or remove, a copy that was not confirmed", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) });
    const changed = vi.fn();
    const copy = sent({ behind: 2, link: "", state: "unconfirmed" });
    const shown = renderWith(<CopyControls copy={copy} words={{ ...words, unconfirmed: true }} onChanged={changed} />, services);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Try again", "Unpublish"]);
    expect(screen.queryByRole("switch")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /^Try again/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 1 }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
    shown.unmount();
    renderWith(<CopyControls copy={copy} words={{ ...words, unconfirmed: true, disconnected: true }} onChanged={changed} />, services);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Unpublish"]);
  });
  it("shares a person's copy again under the @name shown on the source it goes through", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/share-hosts/h1/handle": () => ({ body: { suggested: "mai", suggested_from: "email", server: "mutex.test" } }),
      "POST /api/v1/artifacts/t_1/send": () => ({ body: sent() }),
    });
    const changed = vi.fn();
    const copy = sent({ audience: "person", to: "@bao", link: "", state: "unconfirmed" });
    renderWith(<CopyControls copy={copy} words={{ ...words, unconfirmed: true }} onChanged={changed} />, services);
    expect((await screen.findByText(/They will see you as/)).textContent).toBe("They will see you as @mai on mutex.test Change");
    fireEvent.click(screen.getByRole("button", { name: /^Try again/ }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", host_id: "h1", sync: false, version: 1, as: "mai" });
  });
  it("cancels turning sync on for a behind copy without calling the server", () => {
    const { services, f } = makeServices({});
    renderWith(<CopyControls copy={sent({ behind: 1 })} words={words} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex up to date" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/Keep up to date will update/)).toBeNull();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
  });
  it("turns sync on at once for a copy that is up to date", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/sync": () => ({ body: sent({ sync: "auto" }) }) });
    renderWith(<CopyControls copy={sent()} words={words} onChanged={() => {}} />, services);
    expect(screen.queryByRole("button", { name: /^Update to version/ })).toBeNull();
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex up to date" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
  });
  it("turns sync off", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }) });
    renderWith(<CopyControls copy={sent({ sync: "auto", behind: 1 })} words={words} onChanged={() => {}} />, services);
    expect(screen.getByRole("switch", { name: "Keep the copy on Mutex up to date" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex up to date" }));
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
    fireEvent.click(screen.getByRole("button", { name: "Update to version 2" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Mutex is not answering");
  });
  it("calls a copy sent to a person a copy, not a link", () => {
    const { services } = makeServices({});
    const to = { status: "", where: "sent to @bao", removeAsk: "Take the copy back from @bao?" };
    renderWith(<CopyControls copy={sent({ audience: "person", to: "@bao" })} words={to} onChanged={() => {}} />, services);
    expect(screen.getByRole("button", { name: "Take back" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Unpublish" })).toBeNull();
  });
});

it("can't remove a copy while it is being shared again", async () => {
  let answer: (r: object) => void = () => undefined;
  const { services, f } = makeServices({
    "GET /api/v1/share-hosts/h1/handle": () => ({ body: { handle: "mai", server: "mutex.test" } }),
    "POST /api/v1/artifacts/t_1/send": () => new Promise((r) => (answer = r)),
  });
  const copy = sent({ audience: "person", to: "@bao", state: "unconfirmed" });
  const changed = vi.fn();
  renderWith(<CopyControls copy={copy} words={{ ...words, unconfirmed: true }} onChanged={changed} />, services);
  const remove = () => screen.getByRole("button", { name: "Take back" }) as HTMLButtonElement;
  fireEvent.click(screen.getByRole("button", { name: /^Try again/ }));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/send")).toHaveLength(1));
  expect(remove().disabled).toBe(true);
  answer({ body: copy });
  await waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
  expect(remove().disabled).toBe(false);
});

it("warns before resuming a paused copy", () => {
  renderWith(<CopyControls copy={sent({ sync_paused: true })} words={words} onChanged={() => {}} />, makeServices({}).services);
  expect(screen.getByText(/their edits go there too/i)).toBeTruthy();
});
