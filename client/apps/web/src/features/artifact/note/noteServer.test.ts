// An editor can stay open across a change of server at the same address.
import { createClient } from "@cadenza/app-transport";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { unsentNotes } from "../../../app/keptNotes.ts";
import { HOME, noteServer as remember, servers } from "../../../app/unsentWords.ts";
import { type KeptNote, sendUnsentNotes } from "./noteSending.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import { startNote } from "./noteStart.ts";
import { paper } from "./test/paper.ts";

const A = "a".repeat(64);
const B = "b".repeat(64);
beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
  servers.clear();
  localStorage.clear();
});

async function open(id?: string) {
  remember(HOME, id);
  const at = { id, down: false };
  const server = noteServer(({ path }) => {
    if (path === "/api/v1/version" || path === "/api/v1/me")
      return at.down ? { status: 503, body: {} } : { body: { server_id: at.id, owner_id: "o_owner" } };
    return undefined;
  });
  const client = createClient({ fetch: server.fetch });
  const start = await startNote(client, HOME, {});
  const p = paper("");
  const session = new NoteSession({ scope: HOME, paper: p, show: () => {} }, start);
  const type = (body: string) => {
    p.value = `Plan\n${body}`;
    session.changed();
  };
  return { client, at, server, session, type };
}

const bodies = (scope = HOME) => unsentNotes<KeptNote>(scope).map(({ entry }) => entry.kept.text.body);

it("checks again on exit even after a successful autosave", async () => {
  const { at, server, session, type } = await open(A);
  type("first");
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  expect(server.saves()).toHaveLength(1);
  at.id = B;
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  type("last");
  await session.leave();
  session.close();
  expect(server.saves()).toHaveLength(1);
  expect(bodies()).toEqual(["last"]);
});

it("keeps typing for the original server after the page reconnects elsewhere", async () => {
  const { at, server, session, type, client } = await open(A);
  at.id = B;
  type("first");
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  expect(server.saves()).toEqual([]);
  remember(HOME, B);
  type("last");
  await session.leave();
  session.close();
  expect(bodies()).toEqual([]);
  expect(bodies("home|")).toEqual(["last"]);
  at.id = A;
  remember(HOME, A);
  await sendUnsentNotes(client, HOME);
  expect(server.saves()).toMatchObject([{ body: "last" }]);
  expect(bodies()).toEqual([]);
});

it("retains words if the identity check fails and sends them once it succeeds", async () => {
  const { at, server, session, type } = await open(A);
  at.down = true;
  type("waiting");
  await session.leave();
  expect(server.saves()).toEqual([]);
  expect(bodies()).toEqual(["waiting"]);
  at.down = false;
  await session.leave();
  session.close();
  expect(server.saves()).toMatchObject([{ body: "waiting" }]);
});

it("keeps saving when a server first says its id", async () => {
  const { at, server, session, type } = await open();
  at.id = A;
  type("first");
  await session.flush();
  at.id = B;
  type("second");
  await session.leave();
  session.close();
  expect(server.saves()).toMatchObject([{ body: "first" }]);
  expect(bodies()).toEqual(["second"]);
});

it("does not ask another server to keep a version on exit", async () => {
  const { at, server, session, type } = await open(A);
  type("first");
  await session.flush();
  at.id = B;
  await session.leave();
  session.close();
  expect(server.saves()).toHaveLength(1);
  expect(server.versions("t_1")).toEqual([]);
});

it("hiding can finish the exact new draft already saved without waiting for a read", async () => {
  const { server, session, type } = await open(A);
  type("first");
  await session.flush();
  const before = server.calls.length;
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  await session.leave();
  session.close();
  expect(server.calls.slice(before).map((c) => [c.method, c.body])).toEqual([["POST", undefined]]);
  expect(server.versions("t_1")).toEqual(["first"]);
});

it("even on hide the saved draft stays with its server when another tab has moved on", async () => {
  const { server, session, type, at } = await open(A);
  type("first");
  await session.flush();
  at.id = B;
  localStorage.setItem("cadenza.server/home", `${A.slice(0, 16)} ${B.slice(0, 16)}`);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  await session.leave();
  session.close();
  expect(server.versions("t_1")).toEqual([]);
});
