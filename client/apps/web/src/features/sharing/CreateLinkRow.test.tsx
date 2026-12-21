import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { shareDestPref, syncNewCopiesPref } from "../../app/prefs.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { CreateLinkRow } from "./CreateLinkRow.tsx";
import { sent } from "./fixtures.ts";

const row = {
  kind: "create" as const,
  hostId: "h1",
  title: "Public link on Mutex",
  name: "Mutex",
  address: "mutex.test",
  line: "A copy goes to Mutex (mutex.test). Anyone with the link can read it.",
  dest: "mutex.test",
};
const publish = { "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }) };

afterEach(() => {
  syncNewCopiesPref.set(false);
  shareDestPref.set("");
});

describe("CreateLinkRow", () => {
  it("names the place with its address and creates the link there", async () => {
    const { services, f } = makeServices(publish);
    const done = vi.fn();
    renderWith(<CreateLinkRow id="t_1" row={row} onDone={done} />, services);
    expect(screen.getByText("Public link on Mutex")).toBeTruthy();
    expect(screen.getByText("mutex.test")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Create link on Mutex" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false });
  });
  it("is the main button only where Share starts, and remembers the place a link was made", async () => {
    const { services } = makeServices(publish);
    const done = vi.fn();
    const first = renderWith(<CreateLinkRow id="t_1" row={row} onDone={done} />, services);
    expect(screen.getByRole("button", { name: "Create link on Mutex" }).className).not.toContain("pri");
    first.unmount();
    renderWith(<CreateLinkRow id="t_1" row={{ ...row, start: true, last: true }} onDone={done} />, services);
    const create = screen.getByRole("button", { name: "Create link on Mutex" });
    expect(create.className).toContain("pri");
    expect(screen.getByText("Last used")).toBeTruthy();
    fireEvent.click(create);
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(shareDestPref.get()).toBe("mutex.test");
  });
  it("freezes an older version, which never follows new ones", async () => {
    syncNewCopiesPref.set(true);
    const { services, f } = makeServices(publish);
    renderWith(<CreateLinkRow id="t_1" row={row} version={1} latest={2} onDone={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Create link on Mutex" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 1 }));
  });
  it("follows the saved choice for new copies", async () => {
    syncNewCopiesPref.set(true);
    const { services, f } = makeServices(publish);
    renderWith(<CreateLinkRow id="t_1" row={row} onDone={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Create link on Mutex" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: true }));
  });
  it("sets this source up as a destination first when it has made no public link yet", async () => {
    const { services, f } = makeServices({
      ...publish,
      "POST /api/v1/share-hosts/here": () => ({ body: { id: "h_here", name: "Home", url: "http://c.test", publishes: true } }),
    });
    renderWith(<CreateLinkRow id="t_1" row={{ ...row, hostId: "", name: "Home" }} onDone={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Create link on Home" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toMatchObject({ host_id: "h_here" }));
  });
  it("says why the link could not be made", async () => {
    const { services } = makeServices({
      "POST /api/v1/artifacts/t_1/copies": () => ({
        status: 502,
        body: { error: { kind: "unavailable", message: "Mutex is not answering" } },
      }),
    });
    renderWith(<CreateLinkRow id="t_1" row={row} onDone={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Create link on Mutex" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Mutex is not answering");
  });
});
