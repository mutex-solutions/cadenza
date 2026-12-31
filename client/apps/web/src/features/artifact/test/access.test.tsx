import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { thread } from "../../../app/test/helpers.tsx";
import { access, key, machines, openArtifact, ownView, request, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));

const ok = () => ({ body: {} });

describe("the line under the title", () => {
  const page = (agent: string) => threadView("t1", { thread: thread("t1", { title: "Plan", kind: "page", agent }) });
  it.each([
    ["an agent's post", threadView("t1"), "owner"],
    ["a page you made from a template", page(""), "owner"],
    ["a page you made that follows the level", page(""), "follow"],
    ["an upload", ownView("upload"), "follow"],
  ])("says what agents see of %s", async (_, view, rule) => {
    openArtifact(view, {}, { access: access({ rule }) });
    expect(await screen.findByRole("button", { name: "Agents see the title" })).toBeTruthy();
  });
});

describe("access requests", () => {
  it("shows who asks, their unchecked reason, and allows on the machine with a; Undo brings the request back", async () => {
    let open = [request("ar_1")];
    const { f } = openArtifact(undefined, {
      "GET /api/v1/access-requests": () => ({ body: { requests: open } }),
      "POST /api/v1/access-requests/ar_1/decide": () => {
        open = [];
        return ok();
      },
      "POST /api/v1/access-requests/ar_1/undo": () => {
        open = [request("ar_1")];
        return ok();
      },
    });
    const card = await screen.findByRole("region", { name: "Codex · 3f2a wants to read this" });
    expect(card.textContent).toContain("“I need the copy rules”");
    expect(card.textContent).toContain("The agent's own words, not checked");
    expect(card.textContent).toContain("shop-web");
    expect(card.textContent).toMatch(/expires in 23 h/);
    key("a");
    await waitFor(() => expect(f.of("POST", "/api/v1/access-requests/ar_1/decide")[0]?.body).toEqual({ decision: "allow" }));
    expect(await screen.findByText("Agents on vm0 can read it")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("region", { name: /wants to read this/ })).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/access-requests/ar_1/undo")).toHaveLength(1));
    expect(await screen.findByRole("region", { name: "Codex · 3f2a wants to read this" })).toBeTruthy();
  }, 15_000); // the first test pays for loading the page and viewer modules on a busy CI runner

  it("offers this session only, no, and mutes", async () => {
    const { f } = openArtifact(
      undefined,
      { "POST /api/v1/access-requests/ar_1/decide": ok },
      { requests: [request("ar_1", { denied_at: Date.UTC(2026, 11, 12) })] },
    );
    const card = await screen.findByRole("region", { name: /wants to read this/ });
    expect(card.textContent).toContain("You said no to another session on vm0 on");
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

describe("the ⋯ menu and Agent access", () => {
  it("counts the agents you allowed in the line and the menu", async () => {
    const grant = { id: "g1", artifact_id: "t1", scope: "machine", subject_id: "m_1", origin: "request", created_at: 1, can_edit: false };
    openArtifact(ownView("canvas"), {}, { access: access({ grants: [grant] }) });
    expect((await screen.findByText(/^Readable by/)).textContent).toBe("Readable by Agents on vm0");
    key(".");
    const menu = screen.getByRole("menu", { name: "More" });
    expect(within(menu).getByRole("menuitem", { name: /^Agent access/ }).textContent).toContain("Agents on vm0");
    expect(menu.textContent).not.toContain("Only you");
  });

  it("drops the menu down, picks by letter, and Esc closes it", async () => {
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    key(".");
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
    expect(await screen.findByRole("dialog", { name: "Agent access" })).toBeTruthy();
  });

  it("waits with Agent access for the names of the CLIs, and the line that opened it stays", async () => {
    let answer = () => {};
    openArtifact(ownView("canvas"), {
      "GET /api/v1/machines": () => new Promise((go) => (answer = () => go({ body: machines }))),
    });
    const line = await screen.findByRole("button", { name: /Only you|Same computer|agents/i });
    fireEvent.click(line);
    await act(async () => {});
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(line.isConnected).toBe(true);
    await act(async () => answer());
    const dialog = await screen.findByRole("dialog", { name: "Agent access" });
    expect(within(dialog).getByRole<HTMLButtonElement>("radio", { name: /^Agents on one CLI/ }).disabled).toBe(false);
  });

  it("says All my agents on the page as in the dialog", async () => {
    openArtifact(ownView("canvas"), {}, { access: access({ rule: "agents" }) });
    expect(await screen.findByRole("button", { name: "All my agents" })).toBeTruthy();
  });

  it("doesn't look hidden while All my agents can read it, and is hidden again after", async () => {
    let now = access({ rule: "agents", hidden: true });
    openArtifact(ownView("canvas"), {
      "GET /api/v1/artifacts/t1/access": () => ({ body: now }),
      "POST /api/v1/artifacts/t1/access": () => ((now = access({ rule: "owner", hidden: true })), ok()),
    });
    await screen.findByRole("heading", { level: 1 });
    key("w");
    const dialog = await screen.findByRole("dialog", { name: "Agent access" });
    const hide = () => within(dialog).getByRole<HTMLButtonElement>("switch", { name: "Hide from agents" });
    expect([hide().getAttribute("aria-checked"), hide().disabled]).toEqual(["false", true]);
    expect(dialog.textContent).not.toMatch(/don't know it exists|All your agents/);
    fireEvent.click(within(dialog).getByRole("radio", { name: /^Only you/ }));
    await waitFor(() => expect([hide().getAttribute("aria-checked"), hide().disabled]).toEqual(["true", false]));
  });

  it("sets the rule, a machine, Hidden, and gives and removes access", async () => {
    const grant = {
      id: "g_1",
      artifact_id: "t1",
      scope: "session",
      subject_id: "s_3f2abc",
      origin: "direct",
      created_at: 0,
      can_edit: false,
    };
    const { f } = openArtifact(
      undefined,
      { "POST /api/v1/artifacts/t1/access": ok, "POST /api/v1/grants": () => ({ body: { id: "g_2" } }), "DELETE /api/v1/grants/g_1": ok },
      { access: access({ grants: [grant] }) },
    );
    await screen.findByRole("heading", { level: 1 });
    key("w");
    const dialog = await screen.findByRole("dialog", { name: "Agent access" });
    expect(
      within(dialog)
        .getByRole("radio", { name: /Follow my access level: Same computer/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
    // The signs of the library stand beside the choices they mean; the level has none, as it can mean either.
    const sign = (name: RegExp) =>
      within(dialog)
        .getByRole("radio", { name })
        .querySelector("path")
        ?.getAttribute("d")
        ?.match(/M4 21a8|M1\.25 20/)?.[0];
    expect([/^Follow/, /^Only you/, /^Agents on one CLI/, /^All my agents/].map(sign)).toEqual([
      undefined,
      "M4 21a8",
      "M1.25 20",
      "M1.25 20",
    ]);
    fireEvent.click(within(dialog).getByRole("radio", { name: /Only you/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/access")[0]?.body).toEqual({ rule: "owner", hidden: false }));
    fireEvent.click(within(dialog).getByRole("radio", { name: /Agents on one CLI/ }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/artifacts/t1/access")[1]?.body).toEqual({ rule: "machine", machine_id: "m_1", hidden: false }),
    );
    fireEvent.click(within(dialog).getByRole("switch", { name: "Hide from agents" }));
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
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ post_id: "p_1", kind: "note", text: "Bigger button" }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_5/take-back")).toHaveLength(1));
  });

  it("shares the link on your server and copies the id for agents", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    openArtifact();
    await screen.findByRole("heading", { level: 1 });
    key("S");
    const dialog = await screen.findByRole("dialog", { name: /^Share/ });
    fireEvent.click(within(dialog).getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(`${location.origin}/a/t1`));
    expect(await within(dialog).findByRole("button", { name: "Copied" })).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    key("i");
    await waitFor(() => expect(writeText).toHaveBeenLastCalledWith("cadenza open t1"));
  });
});
