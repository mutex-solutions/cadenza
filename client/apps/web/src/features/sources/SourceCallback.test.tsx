import { act, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SYNC_OFF } from "@cadenza/app-state";
import { setSyncChoice } from "../../app/settingsSync.ts";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import SourceCallback from "./SourceCallback.tsx";

// The sign-in itself has its own tests; here it has just succeeded for Work.
vi.mock("./finish.ts", () => ({ finishSignIn: async () => "work.example" }));

const WORK = "https://work.example";
const choice = () => JSON.parse(localStorage.getItem("cadenza.settings-sync") ?? "null") as { on: boolean; through: string } | null;

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  history.replaceState(null, "", "/sources/callback?code=c&state=s");
});
// A source left running would fetch its library again after the test's page is gone.
let stop = () => {};
afterEach(() => {
  act(() => stop());
  stop = () => {};
  setSyncChoice(SYNC_OFF);
});

/** Comes back from Work's sign-in, with what adding it also asked for. */
function back(also: { sync: boolean; publish: boolean } | null, routes: Routes = {}) {
  localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.example", name: "Work", url: WORK, addedAt: 1 }]));
  localStorage.setItem("cadenza.source-token.work.example", "ref1");
  if (also) sessionStorage.setItem("cadenza.source-also", JSON.stringify({ id: "work.example", ...also }));
  const made = makeServices({
    "GET /api/v1/me": () => ({ body: { owner_id: "o_1" } }),
    "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
    ...routes,
  });
  stop = () => made.services.sources.stop();
  const said: string[] = [];
  made.services.toaster.subscribe(() => said.push(made.services.toaster.getState()?.text ?? ""));
  act(() => {
    made.services.sources.setEnabled(true, "local");
    made.services.sources.setAccount("o_1");
    made.services.sources.start();
  });
  renderWith(<SourceCallback />, made.services);
  return { ...made, said };
}

describe("coming back from a source's sign-in", () => {
  it("goes to the library and changes nothing else when adding the source asked for nothing more", async () => {
    const { f } = back(null);
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(location.search).toBe("");
    expect(choice()).toBeNull();
    expect(f.calls.some((c) => c.url.includes("/connections"))).toBe(false);
  });

  it("turns settings sync on through the source and opens Settings sync to finish", async () => {
    back({ sync: true, publish: false });
    await waitFor(() => expect(location.pathname).toBe("/settings/sync"));
    expect(choice()).toMatchObject({ on: true, through: WORK, joined: false });
    expect(sessionStorage.getItem("cadenza.source-also")).toBeNull();
  });

  it("connects this server to the source for public links: asks here, confirms there with the new sign-in", async () => {
    const { f, said } = back(
      { sync: false, publish: true },
      {
        "POST /api/v1/connections": () => ({ body: { id: "cs_1", code: "ABCD-1234", status: "pending" } }),
        [`POST ${WORK}/api/v1/connections/approve`]: () => ({ body: { name: "home.example" } }),
        "GET /api/v1/connections/cs_1": () => ({ body: { id: "cs_1", status: "connected" } }),
      },
    );
    await waitFor(() => expect(said).toContain("You can now publish on Work"));
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: WORK });
    const approve = f.of("POST", `${WORK}/api/v1/connections/approve`)[0];
    expect(approve?.body).toEqual({ code: "ABCD-1234" });
    expect(new Headers(approve?.headers).get("Authorization")).toBe("Bearer acc");
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(choice()).toBeNull();
  });

  it("says where to finish when the source can't be connected, and still turns sync on", async () => {
    const { said } = back(
      { sync: true, publish: true },
      { "POST /api/v1/connections": () => ({ status: 409, body: { error: { kind: "conflict", message: "no" } } }) },
    );
    await waitFor(() => expect(said).toContain("Couldn't set up publishing on Work. Connect it under Settings → Sharing."));
    await waitFor(() => expect(location.pathname).toBe("/settings/sync"));
    expect(choice()).toMatchObject({ on: true, through: WORK });
  });
});
