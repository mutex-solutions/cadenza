// A new version while questions are open on the one you read: the page stays, says so, and moves when you ask.
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { memoryStorage } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { expect, it } from "vitest";
import { KeyProvider } from "../../../app/keys.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { access, openArtifact, question, threadView } from "./setup.tsx";

const p1 = threadView("t1").posts[0]!;
const p2 = { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] };
const p3 = { ...p2, id: "p_3", seq: 3, title: "Third" };
const asks = (extra = {}) => threadView("t1", { questions: [question("q_1", extra)] });
const version = () => screen.getByRole("tab", { selected: true }).textContent;

function open(view: ThreadView) {
  const made = openArtifact(view);
  const arrives = async (v: ThreadView) => {
    made.update(v);
    await act(async () => void (await made.services.sync.refreshThread("t1")));
  };
  return { ...made, arrives };
}

it("stays on the version with your open questions and shows the new one when you ask", async () => {
  const { arrives } = open(asks());
  await screen.findByRole("region", { name: /^Claude Code asks/ });
  await arrives({ ...asks(), posts: [p1, p2] });
  expect(version()).toMatch(/^Version 1/);
  expect(screen.getByText(/Version 2 is here/)).toBeTruthy();
  await arrives({ ...asks(), posts: [p1, p2, p3] });
  expect(screen.getByText(/Version 3 is here/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Show" }));
  expect(version()).toMatch(/^Version 3/);
  expect(screen.queryByText(/is here/)).toBeNull();
});

it("doesn't jump away when the last question is answered or taken back", async () => {
  const { arrives } = open(asks());
  await screen.findByRole("region", { name: /^Claude Code asks/ });
  await arrives({ ...asks(), posts: [p1, p2] });
  await arrives({ ...asks({ status: "withdrawn" }), posts: [p1, p2] });
  expect(version()).toMatch(/^Version 1/);
  expect(screen.getByText(/Version 2 is here/)).toBeTruthy();
});

it("moves along from a version whose questions are all answered", async () => {
  const { arrives } = open(asks({ status: "answered" }));
  await screen.findByRole("heading", { level: 1 });
  await arrives({ ...asks({ status: "answered" }), posts: [p1, p2] });
  expect(version()).toMatch(/^Version 2/);
});

it("opens on the latest version when only the saved copy still showed the older one", async () => {
  const routes = (view: ThreadView) => ({
    "GET /api/v1/threads/t1": () => ({ body: view }),
    "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    "GET /api/v1/artifacts/t1/access": () => ({ body: access() }),
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  });
  const before = asks();
  let now = before;
  const { services } = makeServices({ ...routes(before), "GET /api/v1/threads/t1": () => ({ body: now }) }, { storage: memoryStorage() });
  await services.sync.openThread("t1");
  now = { ...before, posts: [p1, p2] };
  renderWith(
    <KeyProvider>
      <ArtifactPage id="t1" />
    </KeyProvider>,
    services,
  );
  expect((await screen.findByRole("tab", { selected: true })).textContent).toMatch(/^Version 2/);
});

it("says so when a version arrives while you read an older one you went to", async () => {
  const { arrives } = open({ ...asks({ status: "answered" }), posts: [p1, p2] });
  fireEvent.click(await screen.findByRole("tab", { name: /^Version 1/ }));
  expect(version()).toMatch(/^Version 1/);
  expect(screen.queryByText(/is here/)).toBeNull();
  await arrives({ ...asks({ status: "answered" }), posts: [p1, p2, p3] });
  expect(version()).toMatch(/^Version 1/);
  expect(screen.getByText(/Version 3 is here/)).toBeTruthy();
});

it("on a version you went to for its questions, leads back to the new one, also one that comes later", async () => {
  const { arrives } = open({ ...asks(), posts: [p1, p2] });
  await screen.findByText(/is waiting on version 1/);
  fireEvent.click(screen.getByRole("button", { name: "Show" }));
  await screen.findByText("Retry or quarantine?");
  expect(screen.getByText(/Version 2 is here/)).toBeTruthy();
  await arrives({ ...asks(), posts: [p1, p2, p3] });
  expect(screen.getByText(/Version 3 is here/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Show" }));
  expect(version()).toMatch(/^Version 3/);
});

it("returns with Back to the version of the question you were at, although a newer one came", async () => {
  open(asks());
  fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
  cleanup();
  open({ ...asks(), posts: [p1, p2] });
  await screen.findByRole("region", { name: /^Claude Code asks/ });
  expect(version()).toMatch(/^Version 1/);
  expect(screen.getByText(/Version 2 is here/)).toBeTruthy();
});
