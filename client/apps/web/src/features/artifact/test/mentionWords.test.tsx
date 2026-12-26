/** Only names in the writer's own prose open a person's card. */
import { fireEvent, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { openArtifact, question, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", async () => ({ ...(await import("./idleViewer.ts")), downloadFile: () => undefined }));

const person = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "example.test" };
const reply = { id: "r1", thread: "t1", post: "p_1", created_at: 1000, delivered: true };

async function open(view = threadView("t1"), role = "owner", summary = "") {
  view.posts[0]!.summary_html = `<p>Hi @mai. ${summary}</p>`;
  openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
    "GET /api/v1/settings/mentions": () => ({ body: { level: "view" } }),
    "GET /api/v1/artifacts/t1/sharing": () => ({
      body: {
        role,
        owner: { handle: "long", name: "Long", server: "example.test" },
        people: [{ person, state: "in", role: "view" }],
        links: [],
        copies: [],
      },
    }),
    "GET /api/v1/artifacts/t1/mentions": () => ({ body: { items: [] } }),
  });
  // Wait for the control mention, so an empty roster cannot pass a negative test.
  await screen.findAllByRole("button", { name: "@mai" });
}

it.each(["owner", "view"])("marks sent answer text and note, not question or choice (%s)", async (role) => {
  const view = threadView("t1");
  view.questions.push(question("q1", { status: "answered", waiting: false, text_html: "<p>Ask @mai?</p>" }));
  const answer = {
    ...reply,
    kind: "answer",
    question: "q1",
    choice: "Ask @mai",
    text: "Check with @mai please",
    note: "Hỏi thêm @mai nhé",
    mentions: [
      { field: "text", start: 11, end: 15 },
      { field: "note", start: 9, end: 13 },
    ],
  };
  view.replies.push(answer);
  await open(view, role);
  const words = document.querySelector(".cz-answered-text");
  expect(words?.textContent).toContain("Ask @mai · “Check with @mai please” · “Hỏi thêm @mai nhé”");
  expect(words?.querySelectorAll("button.cz-mention")).toHaveLength(2);
  expect(screen.getAllByRole("button", { name: "@mai" })).toHaveLength(3);
  fireEvent.click(words!.querySelector("button")!);
  expect((await screen.findByRole("dialog", { name: "Mai Tran" })).textContent).toContain("Can view");
});

it.each(["`ask @mai first`", "```\n@mai\n```", "[ask @mai now](https://example.org)"])("leaves %s in a comment alone", async (example) => {
  const view = threadView("t1");
  const comment = {
    ...reply,
    kind: "note",
    text: `Hi @mai.\n${example}`,
    agent_reply: "Ask @mai's team",
    mentions: [
      { field: "text", start: 3, end: 7 },
      { field: "agent_reply", start: 4, end: 8 },
    ],
  };
  view.replies.push(comment);
  await open(view);
  expect(document.querySelector(".reply-words")?.textContent).toContain(example);
  expect(document.querySelectorAll(".reply-words")[0]?.querySelectorAll("button")).toHaveLength(1);
  expect(document.querySelector(".agent-reply button")?.textContent).toBe("@mai");
});

it("marks a possessive and a name before a full-width comma", async () => {
  await open(threadView("t1"), "owner", "Read @mai's offer. 请 @mai，谢谢");
  expect(screen.getAllByRole("button", { name: "@mai" })).toHaveLength(3);
});
