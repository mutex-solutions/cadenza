import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { access, openArtifact, request } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

const ok = () => ({ body: {} });
const key = (k: string) => act(() => void fireEvent.keyDown(document.body, { key: k }));

describe("access requests", () => {
  it("shows who asks, their unchecked reason, and allows on the machine with y; Undo removes the permission", async () => {
    let grants = [] as ReturnType<typeof access>["grants"];
    const { f } = openArtifact(
      undefined,
      {
        "POST /api/v1/access-requests/ar_1/decide": () => {
          grants = [
            { id: "g_1", artifact_id: "t1", scope: "machine", subject_id: "m_1", origin: "request", request_id: "ar_1", created_at: 0 },
          ];
          return ok();
        },
        "GET /api/v1/artifacts/t1/access": () => ({ body: access({ grants }) }),
        "DELETE /api/v1/grants/g_1": ok,
      },
      { requests: [request("ar_1")] },
    );
    const card = await screen.findByRole("region", { name: "Codex · 3f2a wants to read this" });
    expect(card.textContent).toContain("“I need the copy rules”");
    expect(card.textContent).toContain("The agent's own words, not checked");
    expect(card.textContent).toContain("shop-web");
    expect(card.textContent).toMatch(/expires in 23 h/);
    key("y");
    await waitFor(() => expect(f.of("POST", "/api/v1/access-requests/ar_1/decide")[0]?.body).toEqual({ decision: "allow" }));
    expect(await screen.findByText("Agents on vm0 can read it")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/grants/g_1")).toHaveLength(1));
  }, 15_000); // the first test pays for loading the page and viewer modules on a busy CI runner

  it("offers this session only, no, and mutes", async () => {
    const { f } = openArtifact(
      undefined,
      { "POST /api/v1/access-requests/ar_1/decide": ok },
      { requests: [request("ar_1", { denied_at: Date.UTC(2026, 11, 12) })] },
    );
    const card = await screen.findByRole("region", { name: /wants to read this/ });
    expect(card.textContent).toContain("You said no to Codex · 3f2a on");
    for (const name of ["Only this session", "Don't allow and mute this session", "Mute vm0", "Don't allow"]) {
      fireEvent.click(within(card).getByRole("button", { name }));
      await waitFor(() => expect((within(card).getByRole("button", { name }) as HTMLButtonElement).disabled).toBe(false));
    }
    expect(f.of("POST", "/api/v1/access-requests/ar_1/decide").map((c) => (c.body as { decision: string }).decision)).toEqual([
      "allow-session",
      "deny-mute-session",
      "deny-mute-machine",
      "deny",
    ]);
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("leaves out requests for other artifacts and expired ones", async () => {
    openArtifact(undefined, {}, { requests: [request("a", { artifact_id: "t2" }), request("b", { expires_at: Date.now() - 1 })] });
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByRole("region", { name: /wants to read this/ })).toBeNull();
  });
});

describe("the ⋯ menu and Who can read this", () => {
  it("drops the menu down, picks by letter, and Esc closes it", async () => {
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const menu = screen.getByRole("menu", { name: "More" });
    const labels = within(menu)
      .getAllByRole("menuitem")
      .map((m) => m.textContent);
    expect(labels[0]).toMatch(/^Comment/);
    expect(labels.join("|")).not.toMatch(/Rename|Delete/);
    fireEvent.keyDown(menu, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "w" });
    expect(await screen.findByRole("dialog", { name: "Who can read this" })).toBeTruthy();
  });

  it("sets the rule, a machine, Hidden, and gives and removes access", async () => {
    const grant = { id: "g_1", artifact_id: "t1", scope: "session", subject_id: "s_3f2abc", origin: "direct", created_at: 0 };
    const { f } = openArtifact(
      undefined,
      { "POST /api/v1/artifacts/t1/access": ok, "POST /api/v1/grants": () => ({ body: { id: "g_2" } }), "DELETE /api/v1/grants/g_1": ok },
      { access: access({ grants: [grant] }) },
    );
    await screen.findByRole("heading", { level: 1 });
    key("w");
    const dialog = await screen.findByRole("dialog", { name: "Who can read this" });
    expect(
      within(dialog)
        .getByRole("radio", { name: /Follow the level: Same machine/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
    fireEvent.click(within(dialog).getByRole("radio", { name: /Only you/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/access")[0]?.body).toEqual({ rule: "owner", hidden: false }));
    fireEvent.click(within(dialog).getByRole("radio", { name: /Agents on one machine/ }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/artifacts/t1/access")[1]?.body).toEqual({ rule: "machine", machine_id: "m_1", hidden: false }),
    );
    fireEvent.click(within(dialog).getByRole("switch", { name: "Hidden from agents' list" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/access")[2]?.body).toEqual({ rule: "follow", hidden: true }));
    expect(within(dialog).getByText("Codex · 3f2a")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/grants/g_1")).toHaveLength(1));
    fireEvent.click(within(dialog).getByRole("button", { name: "+ Give access" }));
    fireEvent.change(within(dialog).getByRole("combobox", { name: "Give access to" }), { target: { value: "machine:m_1" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Give access" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/grants")[0]?.body).toEqual({ artifact_id: "t1", scope: "machine", subject_id: "m_1" }),
    );
    fireEvent.keyDown(document.activeElement ?? dialog, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("comments on the shown round, with Undo", async () => {
    const { f } = openArtifact(undefined, {
      "POST /api/v1/replies": () => ({ body: { reply: "r_5" } }),
      "POST /api/v1/replies/r_5/take-back": ok,
    });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = screen.getByRole("dialog", { name: "Comment" });
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Bigger button" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Add comment" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")[0]?.body).toEqual({ post_id: "p_1", kind: "note", text: "Bigger button" }));
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_5/take-back")).toHaveLength(1));
  });

  it("shares the link on your server and copies the id for agents", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    key("s");
    const dialog = screen.getByRole("dialog", { name: "Share" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Copy link" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(`${location.origin}/a/t1`));
    expect(await within(dialog).findByRole("button", { name: "Copied" })).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    key("i");
    await waitFor(() => expect(writeText).toHaveBeenLastCalledWith("cadenza open t1"));
  });
});
