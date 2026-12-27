import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { startBackground } from "./background.ts";
import type { Services } from "./services.tsx";

vi.mock("./settingsSync.ts", () => ({ startSettingsSync: () => () => undefined }));
vi.mock("./sendKeptNotes.ts", () => ({ sendKeptNotes: () => () => undefined }));

interface Shown {
  tag: string;
  timestamp: number;
  data: { url: string; kind?: string };
  close(): void;
}
let there: Shown[] = [];
const show = (tag: string, kind = "question", timestamp = 1) => {
  // One stands there per tag.
  there = there.filter((n) => n.tag !== tag);
  there.push({ tag, timestamp, data: { url: `/a/${tag}`, kind }, close: () => void (there = there.filter((n) => n.tag !== tag)) });
};

/** How many questions each artifact has open; an artifact that isn't here is gone. */
let open: Record<string, number> = {};
let onAsk = () => {};
const call = vi.fn(async (_name: string, { params }: { params: { id: string } }) => {
  const questions = open[params.id];
  onAsk();
  if (questions === undefined) throw new ApiError("not_found", "no such artifact", 404);
  if (questions < 0) throw new ApiError("unavailable", "away", 0);
  return { thread: { open_questions: questions } };
});

const heard = new Set<(e?: ChangeEvent) => void>();
const change = async (e?: Partial<ChangeEvent>) => {
  heard.forEach((f) => f(e as ChangeEvent | undefined));
  await settle();
};
const settle = () => vi.waitFor(async () => Promise.resolve()).then(() => new Promise<void>((r) => setTimeout(r, 0)));

let stop = () => {};
async function start() {
  const services = { onChange: (f: (e?: ChangeEvent) => void) => (heard.add(f), () => void heard.delete(f)) } as unknown as Services;
  stop = startBackground({ call } as unknown as Client, services);
  await settle();
}

beforeEach(() => {
  there = [];
  open = {};
  onAsk = () => {};
  heard.clear();
  call.mockClear();
  const reg = { getNotifications: async (o?: { tag?: string }) => there.filter((n) => !o?.tag || n.tag === o.tag) };
  vi.stubGlobal("navigator", Object.create(navigator, { serviceWorker: { value: { getRegistration: async () => reg } } }));
});
afterEach(() => {
  stop();
  vi.unstubAllGlobals();
});
const tags = () => there.map((n) => n.tag);

it("closes a question's notification once it is answered on another device", async () => {
  open = { t_1: 1, t_2: 1 };
  await start();
  show("t_1");
  show("t_2");
  await change({ kind: "question.asked", thread: "t_1" });
  expect(tags()).toEqual(["t_1", "t_2"]);
  open.t_1 = 0;
  await change({ kind: "reply.added", thread: "t_1" });
  expect(tags()).toEqual(["t_2"]);
});

it("closes what was answered while Cadenza was closed, or gone, when it opens or catches up", async () => {
  open = { t_1: 0, t_2: 1 };
  ["t_1", "t_2", "t_gone"].forEach((t) => show(t));
  await start();
  expect(tags()).toEqual(["t_2"]);
  open.t_2 = 0;
  await change();
  expect(tags()).toEqual([]);
});

it("keeps other notifications, and asks the server nothing when no question shows", async () => {
  open = { t_1: 0 };
  show("t_1", "review");
  await start();
  await change({ kind: "reply.added", thread: "t_1" });
  expect(tags()).toEqual(["t_1"]);
  expect(call).not.toHaveBeenCalled();
});

it("keeps a question asked while the server was answering, and one the server can't say anything about", async () => {
  open = { t_1: 0, t_2: -1 };
  show("t_1");
  show("t_2");
  onAsk = () => show("t_1", "question", 2);
  await start();
  expect(tags().sort()).toEqual(["t_1", "t_2"]);
});
