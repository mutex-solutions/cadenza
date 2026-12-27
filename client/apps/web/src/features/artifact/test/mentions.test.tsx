// Only people on this original light up. A pending decision is not a share.
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import * as viewer from "@cadenza/viewer";
import * as roster from "../mentions/useMentionRoster.ts";
import { openArtifact, ownView, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", async (original) => ({
  ...(await import("./idleViewer.ts")),
  drawing: vi.fn((await original<typeof viewer>()).drawing),
  downloadFile: () => undefined,
}));

const person = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "example.test" };
const path = "/api/v1/artifacts/t1";
const decide = `${path}/mentions/o_mai/decide`;
const change = `${path}/people/o_mai`;
function read(state: string, role = "owner", supported = true, handle = "mai", own = false, remember = false) {
  const view = threadView("t1");
  view.posts[0]!.summary_html =
    '<p>Ask <strong>@mai</strong>. @media screen. Not me@mai or @mai/other, @mai@host, @nobody, <a href="/">@mai</a> or <code>@mai</code>.</p>';
  const question = {
    person,
    by_kind: own ? "owner" : "agent",
    by_id: own ? "o_me" : "s_3f2abc",
    excerpt: "Ask @mai.",
    place: "p_1",
    remember,
  };
  return openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
    "GET /api/v1/settings/mentions": () => (supported ? { body: { level: "view" } } : { status: 404 }),
    [`GET ${path}/sharing`]: () => ({
      body: {
        role,
        owner: { handle: "long", name: "Long" },
        people: state === "ask" ? [] : [{ person: { ...person, handle }, role: "view", state }],
        links: [],
        copies: [],
      },
    }),
    [`GET ${path}/mentions`]: () => (supported ? { body: { items: state === "ask" ? [question] : [] } } : { status: 404 }),
    [`POST ${decide}`]: () => ({ body: {} }),
    [`POST ${change}`]: () => ({ body: {} }),
  });
}
it.each([true, false])("asks before inviting and sends allow=%s once", async (allow) => {
  const { f } = read("ask");
  const card = await screen.findByRole("region", { name: /wants to share this with @mai/ });
  expect(card.textContent).toContain("Ask @mai.");
  // The line breaks before the dot, not inside "Can view".
  expect(card.textContent).toContain("Mai Tran · example.test ·\u00a0Can\u00a0view");
  expect(card.textContent).toContain("they can view everything here, including older versions");
  expect(screen.queryByRole("button", { name: "@mai" })).toBeNull();
  expect(f.of("POST", decide)).toHaveLength(0);
  fireEvent.click(within(card).getByRole("button", { name: allow ? "Allow" : "Don't allow" }));
  await waitFor(() => expect(card.isConnected).toBe(false));
  expect(f.of("POST", decide).map((x) => x.body)).toEqual([{ allow }]);
});
it("says that an Allow is remembered only where the card told so", async () => {
  const { f } = read("ask", "owner", true, "mai", false, true);
  const card = await screen.findByRole("region", { name: /wants to share this with @mai/ });
  expect(card.textContent).toContain("Allow also covers later mentions of this person. Undo it in Settings → People.");
  fireEvent.click(within(card).getByRole("button", { name: "Allow" }));
  await waitFor(() => expect(card.isConnected).toBe(false));
  expect(f.of("POST", decide).map((x) => x.body)).toEqual([{ allow: true, remember: true }]);
});
it.each(["post", "drawing"])("lights names on another %s version without rendering the roster again", async (kind) => {
  const view = kind === "drawing" ? ownView("upload", { kind }) : threadView("t1");
  const first = view.posts[0]!;
  view.posts.push({ ...first, id: "p_2", seq: 2 });
  if (kind === "drawing") {
    // The drawing's summary is alt text. Names appear in its comments.
    for (const post of view.posts) {
      const file = {
        name: "map.excalidraw",
        type: "application/octet-stream",
        size: 10,
        sha256: post.id,
        drawing: { shapes: 1, svg: `svg_${post.id}` },
      };
      post.attachments = [{ index: 0, file }];
      view.replies.push({
        id: `r_${post.id}`,
        thread: "t1",
        post: post.id,
        kind: "note",
        created_at: 1000,
        delivered: true,
        text: "Ask @mai.",
        mentions: [{ field: "text", start: 4, end: 8 }],
      });
    }
  } else {
    first.summary_html = "<p>Ask @mai.</p>";
    view.posts[1]!.summary_html = "<p>Later @mai.</p>";
  }
  const renders = vi.spyOn(roster, "useMentionRoster");
  try {
    openArtifact(view, {
      "GET /api/v1/version": () => ({ body: { features: ["share", "drawings"] } }),
      [`GET ${path}/sharing`]: () => ({ body: { role: "owner", people: [{ person, role: "view", state: "in" }], links: [], copies: [] } }),
      [`GET ${path}/mentions`]: () => ({ body: { items: [] } }),
    });
    const later = await screen.findByRole("button", { name: "@mai" });
    expect(renders).toHaveBeenCalled();
    renders.mockClear();
    vi.mocked(viewer.drawing).mockClear();
    fireEvent.click(screen.getByRole("tab", { name: /^Version 1/ }));
    expect(await screen.findByRole("button", { name: "@mai" })).not.toBe(later);
    if (kind === "drawing") expect(viewer.drawing).toHaveBeenCalledTimes(1);
    expect(renders).not.toHaveBeenCalled();
  } finally {
    renders.mockRestore();
  }
});
it("marks a waiting person only in prose and removes by id", async () => {
  const { f } = read("invited");
  const name = await screen.findByRole("button", { name: "@mai" });
  expect(name.classList.contains("waiting")).toBe(true);
  fireEvent.click(name);
  const card = await screen.findByRole("dialog", { name: "Mai Tran" });
  expect(card.textContent).toContain("Invited");
  expect(card.textContent).toContain("They can't see the contents yet.");
  expect(card.textContent).not.toContain("Waiting for");
  fireEvent.click(within(card).getByRole("button", { name: /^Revoke/ }));
  fireEvent.click(within(await screen.findByRole("dialog", { name: "Revoke invitation?" })).getByRole("button", { name: "Revoke" }));
  await waitFor(() => expect(f.of("POST", change)[0]?.body).toEqual({ removed: true }));
});
it("lets a reader see an accepted person's role but never manage them or fetch questions", async () => {
  const { f } = read("in", "view");
  const name = await screen.findByRole("button", { name: "@mai" });
  expect(name.classList.contains("waiting")).toBe(false);
  fireEvent.click(name);
  const card = await screen.findByRole("dialog");
  expect(card.textContent).toContain("Can view");
  expect(within(card).queryByText("Remove")).toBeNull();
  expect(f.of("GET", `${path}/mentions`)).toHaveLength(0);
});
it("leaves names alone on an earlier server with sharing", async () => {
  const { f } = read("in", "owner", false);
  await waitFor(() => expect(f.of("GET", `${path}/mentions`)).toHaveLength(1));
  expect(screen.queryByRole("button", { name: "@mai" })).toBeNull();
});

it("does not light code words even if a participant has that handle", async () => {
  const { f } = read("in", "owner", true, "media");
  await waitFor(() => expect(f.of("GET", `${path}/mentions`)).toHaveLength(1));
  expect(screen.queryByRole("button", { name: "@media" })).toBeNull();
});

it("opens the current person's controls from an invitation notice without removing them", async () => {
  history.replaceState(null, "", "/a/t1?person=o_mai");
  try {
    const { f } = read("invited");
    await screen.findByRole("button", { name: "@mai" });
    const card = screen.getByRole("dialog", { name: "Mai Tran" });
    expect(within(card).getByRole("button", { name: /^Revoke/ })).toBeTruthy();
    expect(f.of("POST", change)).toHaveLength(0);
  } finally {
    history.replaceState(null, "", "/");
  }
});

it("explains an owner mention and offers Invite on the artifact", async () => {
  const { f } = read("ask", "owner", true, "mai", true);
  const card = await screen.findByRole("region", { name: /@mai/ });
  expect(card.textContent).toContain("Your mention didn’t invite @mai");
  expect(card.textContent).toContain("You wrote: “Ask @mai.”");
  fireEvent.click(within(card).getByRole("button", { name: "Invite" }));
  await waitFor(() => expect(card.isConnected).toBe(false));
  expect(f.of("POST", decide).map((x) => x.body)).toEqual([{ allow: true }]);
});
