// Somebody else's artifact, opened to you as itself: whose it is, what you may do, leaving it, and when it closed.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ArtifactSharing, ThreadView } from "@cadenza/app-transport/api";
import { libItem, libPage, type Routes } from "../../../app/test/helpers.tsx";
import { access, openArtifact, ownView, question, request, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", async () => ({ ...(await import("./idleViewer.ts")), downloadFile: () => undefined }));

const long = { id: "", handle: "long", name: "Long", server: "" };
const mai = { id: "", handle: "mai", name: "Mai", server: "" };
const SHARING = "/api/v1/artifacts/t1/sharing";
const LEAVE = "/api/v1/shared-artifacts/t1";
const gone = { status: 404, body: { error: { kind: "not_found", message: "no artifact t1" } } };

const received = (role: string, more: Routes = {}, features = ["share", "put-back"]): Routes => ({
  "GET /api/v1/version": () => ({ body: { features } }),
  [`GET ${SHARING}`]: () => ({
    body: { role, owner: long, people: [{ person: mai, role: "view" }], links: [], copies: [] } as unknown as ArtifactSharing,
  }),
  ...more,
});
const note = (extra: Partial<ThreadView> = {}): ThreadView => ({ ...ownView("canvas"), ...extra });
const topLine = () => screen.findByRole("button", { name: /^Long's · you can/ });
async function menu() {
  fireEvent.click(await screen.findByRole("button", { name: "More" }));
  return screen.findByRole("menu", { name: "More" });
}

beforeEach(() => history.replaceState(null, "", "/a/t1"));
afterEach(() => history.replaceState(null, "", "/"));

describe("somebody else's artifact", () => {
  it("shows a pending people list inside the dialog and retries a failed check there", async () => {
    const held = Promise.withResolvers<void>();
    let down = true;
    const { services } = openArtifact(
      note(),
      received(
        "view",
        {
          "GET /api/v1/library": () => libPage([libItem("t1", { role: "view", from: long })]),
          [`GET ${SHARING}`]: async () => {
            await held.promise;
            return down ? gone : { body: { role: "view", owner: long, people: [] } };
          },
        },
        ["share", "member-agents"],
      ),
    );
    await act(() => services.library.reload());
    fireEvent.click(await topLine());
    const people = within(await screen.findByRole("dialog", { name: "Who can see it" }));
    expect((await people.findByRole("status")).textContent).toBe("Loading…");
    await act(async () => held.resolve());
    expect(people.getByText("You can see all versions. Everyone with access sees your name.")).toBeTruthy();
    expect(people.getByRole("alert").textContent).toContain("Couldn't load sharing.");
    down = false;
    fireEvent.click(people.getByRole("button", { name: "Try again" }));
    expect(await people.findByRole("switch")).toBeTruthy();
    expect(people.queryByRole("alert")).toBeNull();
    expect(people.queryByText("Loading…")).toBeNull();
  });

  it("keeps each saved switch change even when the next read fails", async () => {
    let saved = false;
    const { f } = openArtifact(
      note(),
      received(
        "view",
        {
          [`GET ${SHARING}`]: () => (saved ? gone : { body: { role: "view", owner: long, people: [] } }),
          [`POST ${LEAVE}/agents`]: () => {
            saved = true;
            return { body: {} };
          },
        },
        ["share", "member-agents"],
      ),
    );
    fireEvent.click(await topLine());
    await screen.findByRole("dialog", { name: "Who can see it" });
    const toggle = await screen.findByRole("switch", { name: "Your agents can open this" });
    for (const on of [false, true]) {
      fireEvent.click(toggle);
      await waitFor(() => expect(toggle.getAttribute("aria-checked")).toBe(String(on)));
    }
    expect(f.of("POST", `${LEAVE}/agents`).map((c) => c.body)).toEqual([{ on: false }, { on: true }]);
  });

  it.each(["view", "edit"])("does not offer public publishing on a member's read request (%s)", async (role) => {
    openArtifact(
      note(),
      received(role, { "GET /api/v1/agent-publishing": () => ({ body: { on: true, hosts: [] } }) }, [
        "share",
        "member-agents",
        "agent-publishing",
      ]),
      { requests: [request("ar_1")] },
    );
    await screen.findByRole("button", { name: "Allow on vm0" });
    await act(async () => {});
    expect(screen.queryByText(/can also publish/)).toBeNull();
  });

  it("does not undo a saved switch change when an older read arrives last", async () => {
    const slow = Promise.withResolvers<void>();
    let off = true;
    let hold = false;
    const { f } = openArtifact(
      note(),
      received(
        "view",
        {
          [`GET ${SHARING}`]: async () => {
            const body = { role: "view", owner: long, people: [], agents_off: off };
            if (hold) await slow.promise;
            return { body };
          },
          [`POST ${LEAVE}/agents`]: ({ body }) => {
            off = !(body as { on: boolean }).on;
            hold = !off;
            return { body: {} };
          },
        },
        ["share", "member-agents"],
      ),
    );
    fireEvent.click(await topLine());
    const toggle = await screen.findByRole("switch", { name: "Your agents can open this" });
    // Initial load and a fresh list when the dialog opens, then one read per switch change.
    expect(f.of("GET", SHARING)).toHaveLength(2);
    for (const on of [true, false]) {
      await act(async () => fireEvent.click(toggle));
      expect(toggle.getAttribute("aria-checked")).toBe(String(on));
    }
    expect(f.of("GET", SHARING)).toHaveLength(4);
    await act(async () => slow.resolve());
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });

  it("offers to retry a member's failed agent requests and shows the recovered card", async () => {
    let down = true;
    const { f } = openArtifact(
      note(),
      received(
        "view",
        {
          "GET /api/v1/access-requests": () => (down ? { status: 503 } : { body: { requests: [request("ar_1")] } }),
        },
        ["share", "member-agents"],
      ),
    );
    await topLine();
    const retry = await screen.findByRole("button", { name: "Try again" });
    expect(screen.getByRole("alert").textContent).toContain("Couldn't check agent requests.");
    down = false;
    fireEvent.click(retry);
    expect(await screen.findByRole("button", { name: "Allow on vm0" })).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(f.of("GET", "/api/v1/access-requests").length).toBeGreaterThan(1);
  });

  it("keeps a direct link read-only if the server cannot say whether it supports sharing", async () => {
    const { f } = openArtifact(note({ questions: [question("q1")] }), { "GET /api/v1/version": () => ({ status: 503 }) });
    const more = await menu();
    expect(within(more).queryByRole("menuitem", { name: /^Share/ })).toBeNull();
    expect(within(more).queryByRole("menuitem", { name: /^Leave/ })).toBeNull();
    expect(screen.getByText("Not answered yet")).toBeTruthy();
    expect(f.of("GET", "/api/v1/artifacts/t1/access")).toHaveLength(0);
  });

  it("does not claim ownership while sharing is unknown and lets you retry", async () => {
    let down = true;
    openArtifact(
      note(),
      received(
        "view",
        {
          [`GET ${SHARING}`]: () => (down ? { status: 503 } : { body: { role: "view", owner: long, people: [] } }),
        },
        ["share", "member-agents"],
      ),
    );
    const retry = await screen.findByRole("button", { name: "Try again" });
    expect(screen.getByRole("alert").textContent).toMatch(/sharing/i);
    expect(screen.queryByText("Yours")).toBeNull();
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    down = false;
    fireEvent.click(retry);
    await topLine();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("lets a reader allow their own agent without the owner's access settings", async () => {
    const path = "/api/v1/access-requests/ar_1/decide";
    const { f } = openArtifact(
      note(),
      received(
        "view",
        {
          "GET /api/v1/artifacts/t1/access": () => gone,
          "GET /api/v1/sessions": () => ({
            body: { sessions: [{ id: "s_3f2abc", agent: "codex", repo: "https://example.org/team/field-research.git" }] },
          }),
          [`POST ${path}`]: () => ({ body: {} }),
        },
        ["share", "member-agents"],
      ),
      { requests: [request("ar_1")] },
    );
    await topLine();
    const allow = await screen.findByRole("button", { name: "Allow on vm0" });
    expect(screen.getByText(/field-research/).textContent).toBe("field-research");
    fireEvent.click(allow);
    await waitFor(() => expect(f.of("POST", path)[0]?.body).toEqual({ decision: "allow" }));
  });

  it("says at the top whose it is and what you may do, and lists who can see it", async () => {
    openArtifact(note(), received("edit"));
    const line = await topLine();
    expect(line.textContent?.replace(/\s/g, " ")).toBe("Long's · you can edit");
    expect(screen.queryByText(/Readable by/)).toBeNull();
    fireEvent.click(line);
    const dialog = await screen.findByRole("dialog", { name: "Who can see it" });
    const rows = await within(dialog).findAllByRole("listitem");
    expect(within(dialog).queryByRole("switch")).toBeNull();
    expect(rows.map((li) => li.textContent)).toEqual(["Long@longOwner", "Mai@maiCan view"]);
  });

  it("offers in the menu only what is yours to do", async () => {
    openArtifact(note(), received("view"));
    await topLine();
    const names = within(await menu())
      .getAllByRole("menuitem")
      .map((m) => m.textContent);
    expect(names).toHaveLength(3);
    for (const [n, name] of ["Copy link", "Star", "Leave"].entries()) expect(names[n]).toContain(name);
  });

  it("asks nothing about your agents once it knows, and shows no error for them", async () => {
    const { services } = openArtifact(note(), { ...received("view"), "GET /api/v1/artifacts/t1/access": () => gone });
    await topLine();
    const call = vi.spyOn(services.client, "call");
    act(() => window.dispatchEvent(new Event("online")));
    expect(call.mock.calls.map(([name]) => name)).not.toContain("access");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("folds a long group for a reader, with every question and answer still there in order", async () => {
    const questions = Array.from({ length: 18 }, (_, i) => question(`q_${i}`, { text_html: `<p>Step ${i}?</p>` }));
    questions[3] = question("q_3", { waiting: false, status: "answered" });
    const reply = { id: "r1", kind: "answer", question: "q_3", thread: "t1", choice: "Retry once", created_at: 1, delivered: true };
    openArtifact(threadView("t1", { questions, replies: [reply] }), received("view"));
    await topLine();
    expect(screen.queryAllByText("Not answered yet")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Show all 18 questions" }));
    expect(screen.getAllByText("Not answered yet")).toHaveLength(17);
    expect(screen.getByRole("region", { name: "The answer" }).textContent).toContain("Long answered Retry once");
    fireEvent.click(screen.getByRole("button", { name: "Hide 18 questions" }));
    expect(screen.queryByText("Step 17?")).toBeNull();
  });

  it("shows every question without a form to somebody who can only view, and the answer with the name of who gave it", async () => {
    const reply = { id: "r1", question: "q_2", choice: "Retry once", artifacts: ["t2"], created_at: Date.now(), to: "" };
    const view = threadView("t1", {
      questions: [
        question("q_1", { text_html: "<p>Ship it?</p>" }),
        question("q_3", { text_html: "<p>And then?</p>" }),
        question("q_2", { waiting: false, status: "answered" }),
      ],
      replies: [reply as unknown as ThreadView["replies"][number]],
    });
    openArtifact(view, received("view"));
    await topLine();
    expect(await screen.findAllByText("Not answered yet")).toHaveLength(2);
    expect(screen.getByRole("region", { name: "The answer" }).textContent).toContain("Retry once");
    expect(screen.queryByRole("button", { name: /Send|Retry once|Quarantine/ })).toBeNull();
    expect(screen.getByRole("region", { name: "The answer" }).textContent).toContain("Long answered Retry once · 1 artifact");
    expect(document.body.textContent).not.toContain("You answered");
  });

  it.each([
    ["edit", "/api/v1/artifacts/t1/files/abc"],
    ["owner", "/api/v1/files/abc"],
  ])("asks for a file where it opens, as %s", async (role, path) => {
    const files = [{ sha256: "abc", name: "a.pdf" }];
    const reply = { id: "r1", question: "q_2", text: "See this", created_at: Date.now(), to: "", files };
    const view = threadView("t1", {
      questions: [question("q_2", { waiting: false, status: "answered" })],
      replies: [reply as unknown as ThreadView["replies"][number]],
    });
    const { f } = openArtifact(view, received(role));
    await (role === "edit" ? topLine() : screen.findByText(/You answered/));
    fireEvent.click(await screen.findByRole("button", { name: /a\.pdf/ }));
    expect(screen.queryByText(/with a\.pdf/)).toBeNull();
    await waitFor(() => expect(f.calls.map((c) => c.url.split("?")[0])).toContain(path));
  });

  it("asks before leaving, then goes to the library and says so", async () => {
    const { f, services } = openArtifact(note(), received("edit", { [`DELETE ${LEAVE}`]: () => ({ body: {} }) }));
    await topLine();
    fireEvent.click(within(await menu()).getByRole("menuitem", { name: /^Leave/ }));
    const dialog = await screen.findByRole("dialog", { name: "Leave?" });
    expect(dialog.textContent).toContain("Long will see that you left. What you wrote stays.");
    expect(f.of("DELETE", LEAVE)).toHaveLength(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Leave" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("DELETE", LEAVE)).toHaveLength(1);
    expect(services.toaster.getState()?.text).toBe("You left “Copy rules”");
    expect(services.toaster.getState()?.undo).toBeUndefined();
  });

  it("opens Leave from a row's menu, once it is known whose it is", async () => {
    history.replaceState(null, "", "/a/t1?do=leave");
    openArtifact(note(), received("view"));
    expect(await screen.findByRole("dialog", { name: /^Leave/ })).toBeTruthy();
    expect(location.search).toBe("");
  });

  it("never offers to leave your own", async () => {
    history.replaceState(null, "", "/a/t1?do=leave");
    openArtifact(note(), received("owner"));
    await waitFor(() => expect(location.search).toBe(""));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says whose it was when it closes while you read, without a reason", async () => {
    let open = true;
    const { services } = openArtifact(note(), received("view", { "GET /api/v1/threads/t1": () => (open ? { body: note() } : gone) }));
    await topLine();
    open = false;
    await act(() => services.sync.refreshThread("t1").catch(() => undefined));
    const said = await screen.findByRole("alert");
    expect(said.textContent).toContain("Long");
    expect(screen.queryByText("Copy rules")).toBeNull();
  });

  it.each([
    { hidden: true, alone: "Readable by Only you", agents: "Agents: Only you" },
    { hidden: false, alone: "Agents see the title", agents: "Agents see the title" },
  ])("says on your own what agents see once people are in, and how many can open it: $agents", async ({ hidden, alone, agents }) => {
    const own = (state: string): Routes => {
      const people = [
        { person: mai, role: "view", state },
        { person: { ...mai, handle: "hoa", name: "Hoa" }, role: "edit", state },
      ];
      return {
        "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
        [`GET ${SHARING}`]: () => ({ body: { role: "owner", owner: long, people, links: [], copies: [] } as unknown as ArtifactSharing }),
      };
    };
    const invited = openArtifact(note(), own("invited"), { access: access({ hidden }) });
    expect(await screen.findByRole("button", { name: alone })).toBeTruthy();
    await waitFor(() => expect(invited.f.of("GET", SHARING)).toHaveLength(1));
    // They can't open it yet, so it is still only yours; the page says that they were asked.
    fireEvent.click(await screen.findByRole("button", { name: "2 invited" }));
    expect(await screen.findByRole("dialog", { name: "Who can see it" })).toBeTruthy();
    cleanup();
    openArtifact(note(), own("in"), { access: access({ hidden }) });
    expect(await screen.findByRole("button", { name: agents })).toBeTruthy();
    expect(screen.queryByText(/Readable by/)).toBeNull();
    const more = await menu();
    const item = within(more).getByRole("menuitem", { name: /^Agent access/ }).textContent;
    expect(item).toContain(agents);
    expect(item).not.toContain("Agents: Agents");
    fireEvent.keyDown(more, { key: "Escape" });
    fireEvent.click(screen.getByRole("button", { name: "Shared with 2" }));
    expect(await screen.findByRole("dialog")).toBeTruthy();
  });

  it("says that the page needs an update when others wrote in it, and offers to reload", async () => {
    const refused = {
      status: 409,
      body: { error: { kind: "conflict", message: "update the app to open this", fix: "it opens in the browser", reason: "needs_update" } },
    };
    openArtifact(note(), received("edit", { "GET /api/v1/threads/t1": () => refused }));
    const said = await screen.findByRole("alert");
    expect(said.textContent).toContain("Reload to open this artifact");
    expect(said.textContent).not.toContain("browser");
    expect(within(said).getByRole("button", { name: "Reload" })).toBeTruthy();
    expect(screen.queryByText("Copy rules")).toBeNull();
  });

  describe("while the server can't say whose it is", () => {
    const broken = { status: 500, body: { error: { kind: "internal", message: "Something went wrong" } } };
    const asks = () =>
      threadView("t1", { questions: [question("q_1", { text_html: "<p>Ship it?</p>", choices: ["Yes", "No"], recommend: "Yes" })] });

    it.each([
      ["somebody else's", "view"],
      ["your own", "owner"],
    ])("offers nothing only one of them has, and says so; then it is %s", async (_, role) => {
      let up = false;
      const routes = received(role);
      const known = routes[`GET ${SHARING}`]!;
      openArtifact(asks(), { ...routes, [`GET ${SHARING}`]: (c) => (up ? known(c) : broken) });
      const alert = await screen.findByRole("alert");
      expect(await screen.findByText("Not answered yet")).toBeTruthy();
      expect(screen.queryByRole("radio")).toBeNull();
      const more = await menu();
      expect(within(more).queryByRole("menuitem", { name: /^Leave/ })).toBeNull();
      fireEvent.keyDown(more, { key: "Escape" });
      up = true;
      fireEvent.click(within(alert.parentElement!).getByRole("button", { name: "Try again" }));
      if (role === "view") await topLine();
      else expect(await screen.findByRole("radio", { name: /^Yes/ })).toBeTruthy();
      expect(screen.queryByRole("alert")).toBeNull();
    });

    it("doesn't call a note yours", async () => {
      const { f } = openArtifact(note(), { ...received("view"), [`GET ${SHARING}`]: () => broken });
      await waitFor(() => expect(f.of("GET", SHARING).length).toBeGreaterThan(0));
      expect((await screen.findByRole("navigation", { name: "Where this is" })).textContent).toBe("Copy rules");
    });

    it("shows no form while the answer is on its way", async () => {
      let say = () => undefined as void;
      const wait = new Promise<void>((done) => (say = done));
      const routes = received("view");
      const known = routes[`GET ${SHARING}`]!;
      const { f } = openArtifact(asks(), { ...routes, [`GET ${SHARING}`]: async (c) => (await wait, known(c)) });
      await waitFor(() => expect(f.of("GET", SHARING)).toHaveLength(1));
      expect(await screen.findByText("Not answered yet")).toBeTruthy();
      expect(screen.queryByRole("radio")).toBeNull();
      say();
      await topLine();
      expect(screen.queryByRole("radio")).toBeNull();
    });
  });

  it("keeps the newest answer about what you may do when an older one comes last", async () => {
    const answers: (() => void)[] = [];
    const routes = received("edit");
    const say = (role: string) => received(role)[`GET ${SHARING}`]!;
    const { f } = openArtifact(note(), {
      ...routes,
      [`GET ${SHARING}`]: async (c) => {
        const role = answers.length ? "view" : "edit";
        await new Promise<void>((done) => answers.push(done));
        return say(role)(c);
      },
    });
    await waitFor(() => expect(f.of("GET", SHARING)).toHaveLength(1));
    act(() => void window.dispatchEvent(new Event("online")));
    await waitFor(() => expect(answers).toHaveLength(2));
    await act(async () => answers[1]!());
    expect((await topLine()).textContent?.replace(/\s/g, " ")).toBe("Long's · you can view");
    await act(async () => answers[0]!());
    expect((await topLine()).textContent?.replace(/\s/g, " ")).toBe("Long's · you can view");
  });

  it("asks who can see it again each time that opens", async () => {
    let people = [{ person: mai, role: "view" }];
    openArtifact(note(), {
      ...received("view"),
      [`GET ${SHARING}`]: () => ({ body: { role: "view", owner: long, people, links: [], copies: [] } }),
    });
    const line = await topLine();
    people = [];
    fireEvent.click(line);
    const dialog = await screen.findByRole("dialog", { name: "Who can see it" });
    await waitFor(() => expect(within(dialog).getAllByRole("listitem")).toHaveLength(1));
  });

  it("shows what the agent recommends and why, with nothing to press", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { choices: ["Retry once", "Quarantine"], recommend: "Retry once", reason: "It is safe" })],
    });
    openArtifact(view, received("view"));
    await topLine();
    const list = (await screen.findByText("Quarantine")).closest("ul")!;
    const [first, second] = within(list).getAllByRole("listitem");
    expect(first!.textContent).toMatch(/^Retry once.*It is safe/);
    expect(second!.textContent).toBe("Quarantine");
  });

  it("doesn't say in the list of questions that an answer in it is yours", async () => {
    const reply = { id: "r1", question: "q_2", choice: "Retry once", created_at: Date.now(), to: "" };
    const view = threadView("t1", {
      questions: [question("q_1"), question("q_2", { waiting: false, status: "answered" })],
      replies: [reply as unknown as ThreadView["replies"][number]],
    });
    openArtifact(view, received("edit"));
    await topLine();
    fireEvent.click(document.querySelector(".cz-qbar-where")!);
    const list = await screen.findByRole("dialog");
    expect(list.textContent).toContain("Long answered Retry once");
    expect(list.textContent).not.toContain("You answered");
  });

  it("changes nothing on your own artifact, nor on an older server", async () => {
    for (const [role, features] of [
      ["owner", ["share"]],
      ["view", []],
    ] as const) {
      const { f } = openArtifact(
        note(),
        received(
          role,
          role === "owner" ? { [`GET ${SHARING}`]: () => ({ body: { role, owner: long, people: [], links: [], copies: [] } }) } : {},
          [...features],
        ),
      );
      await screen.findByRole("button", { name: "Edit" });
      await waitFor(() => expect(f.of("GET", "/api/v1/version").length).toBeGreaterThan(0));
      expect(await screen.findByRole("button", { name: "Agents see the title" })).toBeTruthy();
      expect(screen.queryByText(/you can/)).toBeNull();
      if (!features.length) expect(f.of("GET", SHARING)).toHaveLength(0);
      document.body.innerHTML = "";
    }
  });
});

it("marks only my handle in the shared People list", async () => {
  openArtifact(note(), received("view", { "GET /api/v1/people": () => ({ body: { handle: "mai" } }) }));
  fireEvent.click(await topLine());
  const dialog = within(await screen.findByRole("dialog", { name: "Who can see it" }));
  expect(await dialog.findByText("You")).toBeTruthy();
  expect(dialog.getByRole("list", { name: "People" }).classList.contains("cell-g")).toBe(true);
});

describe("a comment on a page its owner made without an agent", () => {
  const page = (made_by: object | undefined): ThreadView => {
    const view = threadView("t1", {
      replies: [{ id: "r_1", kind: "note", thread: "t1", post: "p_1", text: "Check the dates", delivered: false, created_at: Date.now() }],
    });
    view.thread = { ...view.thread, kind: "page", agent: "", machine: "" };
    view.posts = view.posts.map((p) => ({ ...p, made_by })) as ThreadView["posts"];
    return view;
  };

  it("names the owner as its reader, and no agent, in the dialog and beside the comment", async () => {
    openArtifact(page({ kind: "owner" }), received("edit"));
    await topLine();
    expect((await screen.findByText("Check the dates")).closest(".reply")!.textContent).not.toMatch(/picked up|Agent/);
    fireEvent.click(within(await menu()).getByRole("menuitem", { name: /^Comment/ }));
    const dialog = await screen.findByRole("dialog", { name: /Comment/ });
    expect(dialog.textContent).toContain("Long can read your comment here.");
    expect(dialog.textContent).not.toMatch(/agent|next time it checks/i);
  });

  it("still says whether the agent has it when an older server doesn't say who made the version", async () => {
    openArtifact(page(undefined), received("edit"));
    await topLine();
    expect((await screen.findByText("Check the dates")).closest(".reply")!.textContent).toContain("Not picked up yet");
  });

  it("still names the agent where one holds the page and its owner wrote the version", async () => {
    const view = page({ kind: "owner" });
    view.thread = { ...view.thread, agent: "codex", machine: "vm0" };
    openArtifact(view, received("edit"));
    await topLine();
    expect((await screen.findByText("Check the dates")).closest(".reply")!.textContent).toContain("Not picked up yet");
    fireEvent.click(within(await menu()).getByRole("menuitem", { name: /^Comment/ }));
    expect((await screen.findByRole("dialog", { name: /Comment/ })).textContent).toContain("Codex reads it the next time it checks.");
  });

  it("tells the owner that no agent made it, and names nobody as its reader", async () => {
    openArtifact(page({ kind: "owner" }));
    expect((await screen.findByText("Check the dates")).closest(".reply")!.textContent).not.toMatch(/picked up/);
    fireEvent.click(within(await menu()).getByRole("menuitem", { name: /^Comment/ }));
    const dialog = await screen.findByRole("dialog", { name: /Comment/ });
    expect(dialog.textContent).toContain("No agent made this version.");
    expect(dialog.textContent).not.toMatch(/can read your comment/);
  });

  it("still names the agent of a version that an agent made", async () => {
    openArtifact(page({ kind: "agent", agent: "codex", session_id: "s_1" }), received("edit"));
    await topLine();
    expect((await screen.findByText("Check the dates")).closest(".reply")!.textContent).toContain("Not picked up yet");
  });
});
