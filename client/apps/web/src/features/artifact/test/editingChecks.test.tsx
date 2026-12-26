// Several agents on one artifact, found by using it: keys while nobody can get a verdict, and the line after Remove.
import type { Grant } from "@cadenza/app-transport/api";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { access, key, openArtifact, question, request, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

const ok = () => ({ body: {} });
/** A call the page wrongly makes has left by now. */
const settled = () => new Promise((r) => setTimeout(r, 0));
const live = { session_id: "s_maker", agent: "claude-code", machine: "vm-03" };
const codex = { session_id: "s_3f2abc", agent: "codex", machine: "vm0" };
const gone = { session_id: "s_gone", agent: "claude-code", machine: "vm-03", ended: true };

describe("a review whose agent is gone, beside a request to edit", () => {
  it("a does not allow editing in place of the Approve that is off", async () => {
    const decide = "/api/v1/access-requests/ar_1/decide";
    const { f } = openArtifact(
      threadView("t1", { questions: [question("q_1", { review: true, choices: [], asked_by: gone })] }),
      { [`POST ${decide}`]: ok },
      { requests: [request("ar_1", { wants: "edit" })] },
    );
    const review = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    await screen.findByRole("region", { name: /wants to edit this/ });
    const approve = within(review).getByRole("button", { name: /Approve/ }) as HTMLButtonElement;
    await waitFor(() => expect(approve.disabled).toBe(true));
    key("a");
    await settled();
    expect(f.of("POST", decide)).toHaveLength(0);
  }, 15_000);
});

describe("the line after Remove", () => {
  it("goes when the rule changes so that the agent can't read it any more", async () => {
    const grant: Grant = {
      id: "g_1",
      artifact_id: "t1",
      scope: "session",
      subject_id: "s_3f2abc",
      origin: "request",
      created_at: 0,
      can_edit: true,
    };
    let now = access({ rule: "agents", grants: [grant] });
    openArtifact(threadView("t1"), {
      "GET /api/v1/artifacts/t1/access": () => ({ body: now }),
      "DELETE /api/v1/grants/g_1": () => ((now = access({ rule: "agents" })), { body: {} }),
      "POST /api/v1/artifacts/t1/access": () => ((now = access({ rule: "owner" })), { body: {} }),
    });
    await screen.findByRole("heading", { level: 1 });
    key("w");
    const dialog = await screen.findByRole("dialog", { name: "Who can read this" });
    fireEvent.click(await within(dialog).findByRole("button", { name: "Remove" }));
    await within(dialog).findByText(/can still read this/);
    fireEvent.click(within(dialog).getByRole("radio", { name: /Only you/ }));
    await waitFor(() =>
      expect(
        within(dialog)
          .getByRole("radio", { name: /Only you/ })
          .getAttribute("aria-checked"),
      ).toBe("true"),
    );
    expect(within(dialog).queryByText(/can still read this/)).toBeNull();
  }, 15_000);
});

describe("an agent that can't get your words", () => {
  it("a comment on a version you put back says its agent is gone, and goes nowhere until you pick", async () => {
    const view = threadView("t1");
    const back = { ...view, posts: view.posts.map((p) => ({ ...p, made_by: { kind: "owner" } })) } as typeof view;
    const { f } = openArtifact(
      back,
      { "POST /api/v1/replies": () => ({ body: { reply: "r_1" } }) },
      { access: access({ maker: gone, editors: [{ ...gone, by: "maker" }] }) },
    );
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog", { name: "Comment" });
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    expect(await within(dialog).findByText(/Claude Code on vm-03 is gone/)).toBeTruthy();
    expect((within(dialog).getByRole("button", { name: "Add comment" }) as HTMLButtonElement).disabled).toBe(true);
    expect(f.of("POST", "/api/v1/replies")).toHaveLength(0);
  }, 15_000);

  it("Answer again says before you write that the agent can only view it now", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered", asked_by: codex } as object)],
      replies: [
        { id: "r_1", kind: "answer", question: "q_1", thread: "t1", choice: "Retry once", created_at: 1, delivered: true, to: codex },
      ] as unknown as ReturnType<typeof threadView>["replies"],
    });
    openArtifact(view, {}, { access: access({ editors: [{ ...gone, ended: false, by: "maker" }] }) });
    const card = await screen.findByRole("region", { name: /Retry or quarantine/ });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    fireEvent.click(within(card).getByRole("radio", { name: /Quarantine both/ }));
    expect(await within(card).findByText(/Codex on vm0 can't edit this any more/)).toBeTruthy();
    expect((within(card).getByRole("button", { name: /^Send/ }) as HTMLButtonElement).disabled).toBe(true);
  }, 15_000);

  it("keeps Send off when the agent that asked is gone and even its name is not known", async () => {
    const view = threadView("t1", { questions: [question("q_1", { asked_by: { session_id: "s_old", ended: true } })] });
    const { f } = openArtifact(view, {}, { access: access({ maker: live, editors: [{ ...live, by: "maker" }] }) });
    const card = await screen.findByRole("region", { name: "An agent asks" });
    await within(card).findByRole("combobox", { name: /That agent is gone. Send to:/ });
    const choice = within(card).getByRole("radio", { name: /Retry once/ });
    fireEvent.click(choice);
    fireEvent.keyDown(choice, { key: "Enter" });
    await settled();
    expect((within(card).getByRole("button", { name: /^Send/ }) as HTMLButtonElement).disabled).toBe(true);
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
  }, 15_000);

  it("a comment on a version whose agent was not kept goes to the artifact's agent, or waits for a choice", async () => {
    const view = threadView("t1");
    const legacy = { ...view, posts: view.posts.map((p) => ({ ...p, made_by: { kind: "agent" } })) } as typeof view;
    openArtifact(legacy, {}, { access: access({ maker: gone, editors: [{ ...codex, by: "grant" }] }) });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog", { name: "Comment" });
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    expect(await within(dialog).findByRole("combobox", { name: /Claude Code on vm-03 is gone. Send to:/ })).toBeTruthy();
    expect((within(dialog).getByRole("button", { name: "Add comment" }) as HTMLButtonElement).disabled).toBe(true);
  }, 15_000);
});

describe("the agent named on screen", () => {
  it("is named on Answer again and gets the correction", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered", asked_by: codex })],
      replies: [
        { id: "r_1", kind: "answer", question: "q_1", thread: "t1", choice: "Retry once", created_at: 1, delivered: true, to: codex },
      ] as unknown as ReturnType<typeof threadView>["replies"],
    });
    const { f } = openArtifact(
      view,
      { "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_2" } }) },
      { access: access({ editors: [{ ...codex, by: "grant" }] }) },
    );
    const card = await screen.findByRole("region", { name: /Retry or quarantine/ });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    expect(await within(card).findByText("Goes to Codex on vm0")).toBeTruthy();
    fireEvent.click(within(card).getByRole("radio", { name: /Quarantine both/ }));
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({
        choice: "Quarantine both",
        again: true,
        session_id: codex.session_id,
      }),
    );
  }, 15_000);

  it("stands in Ask for changes too, and gets the verdict", async () => {
    const view = threadView("t1", { questions: [question("q_1", { review: true, choices: [], asked_by: codex })] });
    const { f } = openArtifact(
      view,
      { "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }) },
      { access: access({ editors: [{ ...codex, by: "grant" }] }) },
    );
    const card = await screen.findByRole("region", { name: "Codex wants your OK" });
    fireEvent.click(within(card).getByRole("button", { name: /Ask for changes/ }));
    const dialog = await screen.findByRole("dialog", { name: "What should change?" });
    expect(within(dialog).getByText("Goes to Codex on vm0")).toBeTruthy();
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toMatchObject({
        verdict: "request_changes",
        session_id: codex.session_id,
      }),
    );
  }, 15_000);
});

describe("allowing to edit before the copies are known", () => {
  /** The answer about copies waits until it is let go. */
  const heldCopies = () => {
    let release = () => {};
    const held = new Promise<void>((r) => (release = r));
    const copies = [{ id: "c1", audience: "public", sync: "auto", state: "active" }];
    return { release, routes: { "GET /api/v1/artifacts/t1/copies": async () => (await held, { body: { copies } }) } };
  };
  const warning = "This has a public link that updates by itself.";

  it("waits for the line about a link that updates by itself; Don't allow does not", async () => {
    const decide = "/api/v1/access-requests/ar_1/decide";
    const { release, routes } = heldCopies();
    const { f } = openArtifact(undefined, { ...routes, [`POST ${decide}`]: ok }, { requests: [request("ar_1", { wants: "edit" })] });
    const card = await screen.findByRole("region", { name: /wants to edit this/ });
    const off = (name: string) => (within(card).getByRole("button", { name }) as HTMLButtonElement).disabled;
    expect([off("Allow editing"), off("View only"), off("Don't allow")]).toEqual([true, false, false]);
    key("a");
    await settled();
    expect(f.of("POST", decide)).toHaveLength(0);
    release();
    expect(await within(card).findByText(warning)).toBeTruthy();
    key("a");
    await waitFor(() => expect(f.of("POST", decide)[0]?.body).toEqual({ decision: "allow-edit" }));
  }, 15_000);

  it("holds Can edit in Who can read this too", async () => {
    const { release, routes } = heldCopies();
    const grant = { id: "g_1", artifact_id: "t1", scope: "session", subject_id: codex.session_id, origin: "request", created_at: 0 };
    const edit = "/api/v1/grants/g_1/edit";
    const { f } = openArtifact(
      undefined,
      { ...routes, [`POST ${edit}`]: ok },
      { access: access({ grants: [{ ...grant, can_edit: false }] }) },
    );
    await screen.findByRole("heading", { level: 1 });
    key("w");
    const dialog = await screen.findByRole("dialog", { name: "Who can read this" });
    const role = await within(dialog).findByRole("combobox", { name: /can edit or view/ });
    fireEvent.change(role, { target: { value: "Can edit" } });
    await settled();
    expect(f.of("POST", edit)).toHaveLength(0);
    release();
    await within(dialog).findByText(warning);
    fireEvent.change(role, { target: { value: "Can edit" } });
    await waitFor(() => expect(f.of("POST", edit)[0]?.body).toEqual({ can_edit: true }));
  }, 15_000);
});
