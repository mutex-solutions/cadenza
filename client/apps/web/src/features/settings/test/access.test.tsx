import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { grant, machine, session, settingsRoutes } from "./fixtures.ts";

const library = { body: { items: [{ id: "a1", title: "Checkout plan" }], as_of: 1 } };

describe("Settings → Access", () => {
  it("changes the level, notes what stays readable after narrowing, and undoes", async () => {
    let level = 2;
    const grants = [grant("g1", "a1", "machine", "m_1")];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access": () => ({ body: { level } }),
        "GET /api/v1/grants": () => ({ body: { grants } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/library": () => library,
        "POST /api/v1/access/level": (c) => {
          level = (c.body as { level: number }).level;
          return { body: { level, grants } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const same = (await screen.findByRole("radio", { name: /2\. Same computer/ })) as HTMLInputElement;
    await waitFor(() => expect(same.checked).toBe(true));
    fireEvent.click(screen.getByRole("radio", { name: /1\. Own work/ }));
    expect(await screen.findByText("1 artifact is still readable because you gave access.")).toBeTruthy();
    expect(screen.getByText("Agents read without asking: Own work")).toBeTruthy();
    expect(f.of("POST", "/api/v1/access/level")[0]!.body).toEqual({ level: 1 });

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/access/level")[1]?.body).toEqual({ level: 2 }));
    await waitFor(() => expect(same.checked).toBe(true));
    expect(screen.queryByText(/still readable because/)).toBeNull();
  });

  it("saves the last of several quick picks, and Undo goes back to the first", async () => {
    const answers: (() => void)[] = [];
    let level = 2;
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access": () => ({ body: { level } }),
        "POST /api/v1/access/level": (c) =>
          new Promise((ok) =>
            answers.push(() => {
              level = (c.body as { level: number }).level;
              ok({ body: { level, grants: [] } });
            }),
          ),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const at = (n: number) => screen.getAllByRole<HTMLInputElement>("radio")[n - 1]!;
    await screen.findByRole("radio", { name: /2\. Same computer/ });
    await waitFor(() => expect(at(2).checked).toBe(true));
    const sent = () => f.of("POST", "/api/v1/access/level").map((c) => (c.body as { level: number }).level);
    fireEvent.click(at(3));
    await waitFor(() => expect(answers).toHaveLength(1));
    expect(at(3).matches(":disabled")).toBe(false);
    fireEvent.click(at(4));
    fireEvent.click(at(1));
    expect(at(1).checked).toBe(true);
    answers[0]!();
    await waitFor(() => expect(answers).toHaveLength(2));
    answers[1]!();
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(sent()).toEqual([3, 1, 2]));
  });

  it("shows the server's level again when a pick can't be saved", async () => {
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/access": () => ({ body: { level: 2 } }),
        "POST /api/v1/access/level": () => ({ status: 500, body: { error: { kind: "internal", message: "No room" } } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const same = await screen.findByRole<HTMLInputElement>("radio", { name: /2\. Same computer/ });
    await waitFor(() => expect(same.checked).toBe(true));
    fireEvent.click(screen.getByRole("radio", { name: /1\. Own work/ }));
    expect(await screen.findByText(/No room/)).toBeTruthy();
    expect(same.checked).toBe(true);
  });

  it("chooses whether agents edit each other's work, and undoes", async () => {
    let agents_edit = "own";
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access": () => ({ body: { level: 2, agents_edit } }),
        "POST /api/v1/access/agents-edit": (c) => {
          agents_edit = (c.body as { agents_edit: string }).agents_edit;
          return { body: { level: 2, agents_edit, grants: [] } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const edit = await screen.findByRole("heading", { name: "Edit without asking" });
    const [, own] = screen.getAllByRole<HTMLInputElement>("radio", { name: /Own work/ });
    if (!own) throw new Error("no choice of editing");
    expect(own.checked).toBe(true);
    expect(edit).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Each other's work/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/access/agents-edit")[0]?.body).toEqual({ agents_edit: "each_other" }));
    expect(await screen.findByText("Agents edit each other's work too")).toBeTruthy();
    await waitFor(() => expect(own.checked).toBe(false));

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/access/agents-edit")[1]?.body).toEqual({ agents_edit: "own" }));
    await waitFor(() => expect(own.checked).toBe(true));
  });

  it("keeps the keyboard's place while a choice is saved, and sends one at a time", async () => {
    let answer = (): void => undefined;
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access": () => ({ body: { level: 2, agents_edit: "own" } }),
        "POST /api/v1/access/agents-edit": () =>
          new Promise((done) => {
            answer = () => done({ body: { level: 2, agents_edit: "each_other", grants: [] } });
          }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const other = (await screen.findByRole("radio", { name: /Each other's work/ })) as HTMLInputElement;
    other.focus();
    fireEvent.click(other);
    await waitFor(() => expect(f.of("POST", "/api/v1/access/agents-edit")).toHaveLength(1));
    // A disabled group would drop the focus in a browser.
    expect(other.closest("fieldset")!.disabled).toBe(false);
    expect(document.activeElement).toBe(other);
    fireEvent.click(other);
    answer();
    expect(await screen.findByText("Agents edit each other's work too")).toBeTruthy();
    expect(f.of("POST", "/api/v1/access/agents-edit")).toHaveLength(1);
  });

  it("leaves the choice out on a server that doesn't know it", async () => {
    const { services } = makeServices(settingsRoutes({ "GET /api/v1/access": () => ({ body: { level: 2 } }) }));
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    await screen.findByRole("radio", { name: /2\. Same computer/ });
    expect(screen.queryByText("Edit without asking")).toBeNull();
    expect(screen.queryByRole("radio", { name: /Each other's work/ })).toBeNull();
  });

  it("reviews every permission grouped by who has it, and removes one", async () => {
    let grants = [grant("g1", "a1", "machine", "m_1"), grant("g2", "a1", "session", "s_1", "request")];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/grants": () => ({ body: { grants } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1", { agent: "codex", cwd: "/srv/api" })] } }),
        "GET /api/v1/library": () => library,
        "DELETE /api/v1/grants/g1": () => {
          grants = grants.filter((g) => g.id !== "g1");
          return {};
        },
        "POST /api/v1/grants": () => ({ body: { grant: "g3" } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Review all access you gave" }));
    const dialog = screen.getByRole("dialog", { name: "Access you gave" });
    await within(dialog).findByText("Agents on vm-01");
    expect(within(dialog).getByText("Codex · 1 on vm-01")).toBeTruthy();
    expect(within(dialog).getByText("Allowed once")).toBeTruthy();
    expect(within(dialog).getAllByRole("link", { name: "Checkout plan" })[0]!.getAttribute("href")).toBe("/a/a1");
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove Agents on vm-01 from Checkout plan" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/grants/g1")).toHaveLength(1));
    expect(await screen.findByText("Removed access to “Checkout plan”")).toBeTruthy();
    await waitFor(() => expect(within(dialog).queryByText("Agents on vm-01")).toBeNull());
    // Outside the open dialog the page is inert: the message sits inside it.
    expect(dialog.contains(screen.getByRole("button", { name: "Undo" }))).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/grants")[0]?.body).toEqual({ artifact_id: "a1", scope: "machine", subject_id: "m_1" }),
    );
  });

  it("doesn't say that nothing is readable when it couldn't be read", async () => {
    const { services } = makeServices({ ...settingsRoutes(), "GET /api/v1/grants": () => ({ status: 500, body: {} }) });
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Review all access you gave" }));
    await act(async () => undefined);
    expect(screen.getByRole("dialog", { name: "Access you gave" })).toBeTruthy();
    expect(screen.queryByText("Nothing beyond your access level.")).toBeNull();
  });

  it("says when nothing is readable beyond the level", async () => {
    const { services } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Review all access you gave" }));
    expect(await screen.findByText("Nothing beyond your access level.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("Settings → Requests", () => {
  it("answers a waiting access request and unmutes a machine", async () => {
    let requests = [
      {
        id: "r1",
        artifact_id: "a1",
        session_id: "s_1",
        machine_id: "m_1",
        reason: "to compare",
        status: "open",
        created_at: Date.now(),
        expires_at: 0,
      },
    ];
    let mutes = [{ id: "mu_1", scope: "machine", subject_id: "m_1", created_at: 1 }];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access-requests": () => ({ body: { requests } }),
        "GET /api/v1/mutes": () => ({ body: { mutes } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1", { repo: "acme/shop" })] } }),
        "GET /api/v1/library": () => library,
        "POST /api/v1/access-requests/r1/decide": () => {
          requests = [];
          return {};
        },
        "DELETE /api/v1/mutes/mu_1": () => {
          mutes = [];
          return {};
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    expect(await screen.findByText("Claude Code · 1 on vm-01 wants to read “Checkout plan”")).toBeTruthy();
    expect(screen.getByText(/Reason \(the agent's words\): “to compare” · shop · /)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Only this session" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/access-requests/r1/decide")[0]?.body).toEqual({ decision: "allow-session" }));
    expect(await screen.findByText("Allowed for that session only")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Unmute" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/mutes/mu_1")).toHaveLength(1));
    await waitFor(() => expect(screen.queryByRole("heading", { name: "Requests" })).toBeNull());
  });

  it("says on the button that allowing lets every agent on that computer read", async () => {
    const r = { id: "r1", artifact_id: "a1", session_id: "s_1", machine_id: "m_1", status: "open", created_at: 1, expires_at: 9e15 };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access-requests": () => ({ body: { requests: [r] } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1")] } }),
        "GET /api/v1/library": () => library,
        "POST /api/v1/access-requests/r1/decide": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Allow on vm-01" }));
    expect(await screen.findByText("Agents on vm-01 can read it")).toBeTruthy();
    expect(f.of("POST", "/api/v1/access-requests/r1/decide")[0]?.body).toEqual({ decision: "allow" });
  });

  it("answers a request to edit with Allow editing or View only, and names the links that update by themselves", async () => {
    const base = { id: "r1", artifact_id: "t1", session_id: "s_1", machine_id: "m_1", status: "open", created_at: 1, expires_at: 9e15 };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/access-requests": () => ({ body: { requests: [{ ...base, wants: "edit" }] } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1")] } }),
        "GET /api/v1/artifacts/t1/copies": () => ({ body: { copies: [{ id: "c1", audience: "public", sync: "auto", state: "active" }] } }),
        "POST /api/v1/access-requests/r1/decide": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    expect(await screen.findByText(/wants to edit/)).toBeTruthy();
    expect(await screen.findByText("This has a public page that updates automatically.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Allow editing" }));
    expect(await screen.findByText("That session can edit it")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "View only" }));
    expect(await screen.findByText("That session can view it, not edit it")).toBeTruthy();
    expect(f.of("POST", "/api/v1/access-requests/r1/decide").map((c) => c.body)).toEqual([
      { decision: "allow-edit" },
      { decision: "allow-session" },
    ]);
  });

  it("keeps Allow editing off until it is known which copies update by themselves", async () => {
    let release = () => {};
    const held = new Promise<void>((r) => (release = r));
    const base = { id: "r1", artifact_id: "t1", session_id: "s_1", machine_id: "m_1", status: "open", created_at: 1, expires_at: 9e15 };
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/access-requests": () => ({ body: { requests: [{ ...base, wants: "edit" }] } }),
        "GET /api/v1/artifacts/t1/copies": async () => (await held, { body: { copies: [] } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    const allow = (await screen.findByRole("button", { name: "Allow editing" })) as HTMLButtonElement;
    expect(allow.disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Don't allow" }) as HTMLButtonElement).disabled).toBe(false);
    release();
    await waitFor(() => expect(allow.disabled).toBe(false));
  });

  it("says after Remove in Access you gave when that agent can still read it", async () => {
    let grants = [grant("g1", "a1", "session", "s_1", "request")];
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/grants": () => ({ body: { grants } }),
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1")] } }),
        "GET /api/v1/artifacts/a1/access": () => ({ body: { artifact_id: "a1", rule: "agents", hidden: false, grants: [], editors: [] } }),
        "DELETE /api/v1/grants/g1": () => ((grants = []), {}),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "access" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Review all access you gave" }));
    fireEvent.click(await screen.findByRole("button", { name: /^Remove / }));
    expect(await screen.findByText(/^Removed access to “.+”\. Claude Code can still read this \(All my agents\)\.$/)).toBeTruthy();
  });
});
