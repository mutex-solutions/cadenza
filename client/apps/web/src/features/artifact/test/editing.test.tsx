// Several agents on one artifact: the request to edit, who can edit it, who made a version, and who gets what you write.
import type { ArtifactAccess, Grant } from "@cadenza/app-transport/api";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { access, key, openArtifact, ownView, question, request, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

const ok = () => ({ body: {} });
const maker = { session_id: "s_maker", agent: "claude-code", machine: "vm-03" };
const codex = { session_id: "s_3f2abc", agent: "codex", machine: "vm0" };
const grant = (extra: Partial<Grant> = {}): Grant => ({
  id: "g_1",
  artifact_id: "t1",
  scope: "session",
  subject_id: codex.session_id,
  origin: "request",
  created_at: 0,
  can_edit: true,
  ...extra,
});
/** The sessions that may edit, as the server lists them. */
const editors = (...list: (typeof codex)[]) => ({ editors: list.map((e) => ({ ...e, by: "grant" })) });
const disabled = (e: HTMLElement) => (e as HTMLButtonElement).disabled;

describe("a request to edit", () => {
  const decide = "/api/v1/access-requests/ar_1/decide";
  const wants = { requests: [request("ar_1", { wants: "edit" })] };

  it("says what editing gives and which copies update by themselves; a allows it, with Undo", async () => {
    const copies = [
      { id: "c1", audience: "public", sync: "auto", state: "active" },
      { id: "c2", audience: "person", sync: "auto", state: "active" },
    ];
    const { f } = openArtifact(
      undefined,
      { [`POST ${decide}`]: ok, "GET /api/v1/artifacts/t1/copies": () => ({ body: { copies } }) },
      wants,
    );
    const card = await screen.findByRole("region", { name: "Codex · 3f2a wants to edit this" });
    expect(card.textContent).toContain("It can add versions and read your earlier answers here.");
    expect(await within(card).findByText("This has a public page that updates by itself.")).toBeTruthy();
    expect(within(card).getByText("A copy you sent updates by itself.")).toBeTruthy();
    key("a");
    await waitFor(() => expect(f.of("POST", decide)[0]?.body).toEqual({ decision: "allow-edit" }));
    expect(await screen.findByText("Codex · 3f2a can edit it")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Undo" })).toBeTruthy();
  }, 15_000); // the first test pays for loading the page

  it("offers View only and Don't allow, and nothing that would let a whole computer edit", async () => {
    const { f } = openArtifact(undefined, { [`POST ${decide}`]: ok }, wants);
    const card = await screen.findByRole("region", { name: /wants to edit this/ });
    expect(within(card).queryByRole("button", { name: /^Allow on|^Only this session/ })).toBeNull();
    for (const name of ["View only", "Don't allow"]) {
      fireEvent.click(within(card).getByRole("button", { name }));
      await waitFor(() => expect(disabled(within(card).getByRole("button", { name }))).toBe(false));
    }
    expect(f.of("POST", decide).map((c) => c.body)).toEqual([{ decision: "allow-session" }, { decision: "deny" }]);
  });

  it("says so when the copies can't be checked", async () => {
    openArtifact(undefined, { "GET /api/v1/artifacts/t1/copies": () => ({ status: 500 }) }, wants);
    expect(await screen.findByText("Couldn't check whether a copy of this updates by itself.")).toBeTruthy();
  });
});

describe("who can edit, in Who can read this", () => {
  const open = async (acc: ArtifactAccess, routes = {}) => {
    const made = openArtifact(undefined, routes, { access: acc });
    await screen.findByRole("heading", { level: 1 });
    key("w");
    return { ...made, dialog: await screen.findByRole("dialog", { name: "Who can read this" }) };
  };

  it("names the maker, and switches a session between Can edit and Can view", async () => {
    const { f, dialog } = await open(access({ maker, grants: [grant()] }), { "POST /api/v1/grants/g_1/edit": ok });
    expect(await within(dialog).findByText("made it · can edit")).toBeTruthy();
    const role = within(dialog).getByRole("combobox", { name: /can edit or view/ }) as HTMLSelectElement;
    expect(role.value).toBe("Can edit");
    fireEvent.change(role, { target: { value: "Can view" } });
    await waitFor(() => expect(f.of("POST", "/api/v1/grants/g_1/edit")[0]?.body).toEqual({ can_edit: false }));
  });

  it("says after Remove when that agent can still read it", async () => {
    const { dialog } = await open(access({ rule: "agents", maker, grants: [grant()] }), { "DELETE /api/v1/grants/g_1": ok });
    fireEvent.click(await within(dialog).findByRole("button", { name: "Remove" }));
    expect(await within(dialog).findByText("Codex can still read this: all your agents can.")).toBeTruthy();
  });

  it("lists who edits by the setting, and says after Remove when that agent still can", async () => {
    const other = { session_id: "s_9d0e11", agent: "gemini", machine: "vm0" };
    const bySetting = (...list: (typeof codex)[]) => list.map((e) => ({ ...e, by: "setting" }));
    let acc = access({ maker, grants: [grant()], editors: [{ ...codex, by: "grant" }, ...bySetting(other)] });
    const { dialog } = await open(acc, {
      "GET /api/v1/artifacts/t1/access": () => ({ body: acc }),
      "DELETE /api/v1/grants/g_1": () => {
        acc = access({ maker, grants: [], editors: bySetting(codex, other) });
        return { body: {} };
      },
    });
    expect(await within(dialog).findByText("Gemini on vm0")).toBeTruthy();
    expect(within(dialog).getAllByText("can edit · agents edit each other's work")).toHaveLength(1);
    // There can be many of them: what can be changed comes first.
    const text = dialog.textContent ?? "";
    expect(text.indexOf("Give access")).toBeLessThan(text.indexOf("Gemini on vm0"));
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
    expect(
      await within(dialog).findByText(
        "Codex can still edit this: Settings lets your agents edit each other's work. Give it access as Can view to stop that.",
      ),
    ).toBeTruthy();
    expect(within(dialog).getAllByText("can edit · agents edit each other's work")).toHaveLength(2);
  });

  it("shows none of it on an older server", async () => {
    const { dialog } = await open(access({ grants: [grant({ can_edit: undefined })] }));
    expect(await within(dialog).findByText("Codex · 3f2a")).toBeTruthy();
    expect(within(dialog).queryByRole("combobox", { name: /can edit or view/ })).toBeNull();
    expect(dialog.textContent).not.toContain("made it");
  });
});

describe("who made a version and who gets what you write", () => {
  const asked = (asked_by?: object) => threadView("t1", { questions: [question("q_1", { asked_by } as object)] });
  const by = (made_by: object, base = threadView("t1")) => ({ ...base, posts: base.posts.map((p) => ({ ...p, made_by })) }) as typeof base;
  const answer = "/api/v1/questions/q_1/answer";
  const send = (card: HTMLElement) => within(card).getByRole("button", { name: /^Send/ });

  it("names the agent or you beside the version, and nothing on an older server", async () => {
    openArtifact(by({ kind: "agent", ...codex }));
    expect(await screen.findByText("v1 · Codex on vm0")).toBeTruthy();
  });

  it("sends an answer to the agent that asked, named on the card", async () => {
    const { f } = openArtifact(
      asked(codex),
      { [`POST ${answer}`]: () => ({ body: { reply: "r_1" } }) },
      { access: access(editors(maker, codex)) },
    );
    const card = await screen.findByRole("region", { name: "Codex asks" });
    expect(within(card).getByText("Goes to Codex on vm0")).toBeTruthy();
    fireEvent.click(within(card).getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send(card));
    await waitFor(() => expect(f.of("POST", answer)[0]?.body).toEqual({ choice: "Retry once", session_id: codex.session_id }));
  });

  it("sends nothing when that agent is gone until you pick who gets it", async () => {
    const { f } = openArtifact(
      asked({ ...codex, ended: true }),
      { [`POST ${answer}`]: () => ({ body: { reply: "r_1" } }) },
      { access: access(editors(maker)) },
    );
    const card = await screen.findByRole("region", { name: "Codex asks" });
    const pick = (await within(card).findByRole("combobox", { name: /Codex on vm0 is gone. Send to:/ })) as HTMLSelectElement;
    expect(pick.value).toBe("");
    const choice = within(card).getByRole("radio", { name: /Retry once/ });
    fireEvent.click(choice);
    expect(disabled(send(card))).toBe(true);
    fireEvent.keyDown(choice, { key: "Enter" });
    expect(f.of("POST", answer)).toHaveLength(0);
    fireEvent.change(pick, { target: { value: maker.session_id } });
    fireEvent.click(send(card));
    await waitFor(() => expect(f.of("POST", answer)[0]?.body).toEqual({ choice: "Retry once", session_id: maker.session_id }));
    expect(await screen.findByText("Sent to Claude Code on vm-03")).toBeTruthy();
  });

  it("keeps the words and offers the others when the server refuses", async () => {
    let acc = access(editors(maker, codex));
    openArtifact(asked(codex), {
      "GET /api/v1/artifacts/t1/access": () => ({ body: acc }),
      [`POST ${answer}`]: () => {
        acc = access(editors(maker));
        return { status: 409, body: { error: { kind: "conflict", message: "Codex can't edit this" } } };
      },
    });
    const card = await screen.findByRole("region", { name: "Codex asks" });
    await within(card).findByText("Goes to Codex on vm0");
    fireEvent.click(within(card).getByRole("radio", { name: /Retry once/ }));
    fireEvent.change(within(card).getByRole("textbox"), { target: { value: "but only once" } });
    fireEvent.click(send(card));
    expect(await within(card).findByRole("combobox", { name: /can't edit this any more. Send to:/ })).toBeTruthy();
    expect((within(card).getByRole("textbox") as HTMLTextAreaElement).value).toBe("but only once");
    expect(disabled(send(card))).toBe(true);
  });

  it("holds Approve too while nobody can get it, and offers Dismiss", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { review: true, choices: [], asked_by: { ...codex, ended: true } } as object)],
    });
    const { f } = openArtifact(view, { "POST /api/v1/questions/q_1/dismiss": ok }, { access: access() });
    const card = await screen.findByRole("region", { name: "Codex wants your OK" });
    expect(await within(card).findByText(/No other agent can edit this, so there is nobody to send it to/)).toBeTruthy();
    expect(disabled(within(card).getByRole("button", { name: /Approve/ }))).toBe(true);
    key("a");
    expect(f.of("POST", answer)).toHaveLength(0);
    fireEvent.click(within(card).getByRole("button", { name: "Dismiss" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/dismiss")).toHaveLength(1));
  });

  it("offers no Dismiss while the agent that asked can get the answer", async () => {
    const view = threadView("t1", { questions: [question("q_1", { review: true, choices: [], asked_by: codex })] });
    openArtifact(view, {}, { access: access(editors(codex)) });
    const card = await screen.findByRole("region", { name: "Codex wants your OK" });
    expect(within(card).getByText("Goes to Codex on vm0")).toBeTruthy();
    expect(within(card).queryByRole("button", { name: "Dismiss" })).toBeNull();
  });

  it("comments on an agent's version of your canvas, to the agent that made it", async () => {
    const { f } = openArtifact(
      by({ kind: "agent", ...codex }, ownView("canvas")),
      { "POST /api/v1/replies": () => ({ body: { reply: "r_5" } }) },
      { access: access(editors(codex)) },
    );
    await screen.findByText("v1 · Codex on vm0");
    key("c");
    const dialog = await screen.findByRole("dialog", { name: "Comment" });
    expect(within(dialog).getByText("Goes to Codex on vm0")).toBeTruthy();
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Add comment" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/replies")[0]?.body).toEqual({
        post_id: "p_1",
        kind: "note",
        text: "Shorter",
        session_id: codex.session_id,
        send_id: expect.any(String),
      }),
    );
  });

  it("says nothing about either on an older server", async () => {
    openArtifact(asked());
    const card = await screen.findByRole("region", { name: "Claude Code asks" });
    expect(card.textContent).not.toMatch(/Goes to|gone/);
    expect(document.querySelector(".cz-by")).toBeNull();
  });
});
