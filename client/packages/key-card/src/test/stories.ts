/** The calls about keys as a server answers them, for the tests of the screens. No real key is here, and none may be. */
import { ApiError, type Client } from "@cadenza/app-transport";
import { keyEndpoints, type KeyEndpointName } from "@cadenza/app-transport/keysApi";
import transcripts from "../testdata/transcripts.json";
import vectors from "../testdata/vectors.json";
import type { Pin, Why } from "../types.ts";

/**
 * One call of a story. Words after $ stand for values. kind and reason are those of a refusal. from: the screen under test
 * doesn't make this call; another device does ("other"), or nobody, to show what the server refuses ("nobody").
 */
export interface StoryStep {
  route: string;
  who: string;
  from?: string;
  method: string;
  path: string;
  send?: Record<string, unknown>;
  status: number;
  kind?: string;
  reason?: string;
  get?: Record<string, unknown>;
}

const stories: { name: string; steps: StoryStep[] }[] = transcripts.stories;

/** What the words after $ stand for: the examples both sides read. */
export const storyValues: Readonly<Record<string, string>> = {
  account: vectors.request_fields.account,
  helper: vectors.helper_id,
  id: vectors.request_fields.id,
  machine: vectors.request_fields.machine,
  name: "Studio",
  pair: vectors.pair,
  pair_sig: vectors.pair_sig,
  request: vectors.request,
  request_sig: vectors.sig,
  sealed: vectors.sealed_by_go,
  sealed_2: vectors.sealed_again_by_go, // the same key for the same request: other bytes
};

function filled(x: unknown): unknown {
  if (Array.isArray(x)) return x.map(filled);
  if (x && typeof x === "object") return Object.fromEntries(Object.entries(x).map(([k, v]) => [k, filled(v)]));
  if (typeof x !== "string" || !x.startsWith("$")) return x;
  const value = storyValues[x.slice(1)];
  if (value === undefined) throw new Error(`No example value for ${x}`);
  return value;
}

const plain = (x: unknown): string =>
  JSON.stringify(x, (_, v: unknown) =>
    v && typeof v === "object" && !Array.isArray(v) ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => (a < b ? -1 : 1))) : v,
  ) ?? "nothing";

/** What the devices of a signed-in person send in the story, and get. For one screen take screenSteps. */
export function ownerSteps(name: string): StoryStep[] {
  const story = stories.find((s) => s.name === name);
  if (!story) throw new Error(`No story is called ${name}`);
  return story.steps
    .filter((s) => s.who === "owner")
    .map((s) => ({ ...s, send: filled(s.send) as StoryStep["send"], get: filled(s.get) as StoryStep["get"] }));
}

/** What one screen sends in the story, and gets: without what comes from others and from nobody. */
export const screenSteps = (name: string): StoryStep[] => ownerSteps(name).filter((s) => !s.from);

export const storyNames: readonly string[] = stories.map((s) => s.name);

interface Options {
  params?: Record<string, string>;
  body?: unknown;
}

/** 2,160 bytes in their one spelling: whole groups of four letters, so no letter has bits to spare. */
const isSealed = (x: unknown): boolean => typeof x === "string" && /^[\w-]{2880}$/.test(x);

/** What was sent, as the step has it: allowing without unblock is the same as unblock false, and every seal has other bytes. */
function asInStory(body: unknown, step: StoryStep | undefined): unknown {
  if (!step?.send || !body || typeof body !== "object") return body;
  const sent: Record<string, unknown> = { ...body };
  if (step.route === "key-helper-approve" && sent.unblock === false) delete sent.unblock;
  if ("sealed" in step.send && isSealed(sent.sealed)) sent.sealed = step.send.sealed;
  return sent;
}

/**
 * A client whose server offers keys and answers with steps in their order. Another call than the next one is an error,
 * and left() names it; without one left() has the routes that were not called.
 */
export function playSteps(steps: readonly StoryStep[], baseUrl = vectors.request_fields.server) {
  let next = 0;
  let wrong = "";
  const call = async (route: string, options: Options = {}): Promise<unknown> => {
    if (route === "version") return { features: ["agent-keys"] };
    const step = steps[next];
    const { path } = keyEndpoints[route as KeyEndpointName];
    const param = (name: string): string => {
      const value: unknown = options.params?.[name];
      return typeof value === "string" ? value : `(${name}: ${plain(value)})`;
    };
    const got = [route, path.replace(/\{(\w+)\}/g, (_, p: string) => param(p)), plain(asInStory(options.body, step))].join(" ");
    const at = step && step.path.replace(/\$(\w+)/g, (_, p: string) => storyValues[p] ?? "");
    const want = step ? [step.route, at, plain(step.send)].join(" ") : "nothing more";
    if (!step || got !== want) {
      wrong ||= `got ${got}, want ${want}`;
      throw new Error(wrong);
    }
    next += 1;
    if (step.kind) throw new ApiError(step.kind, "An example of a refusal.", step.status, undefined, undefined, { reason: step.reason });
    return structuredClone(step.get);
  };
  return {
    client: { call, baseUrl } as unknown as Pick<Client, "call" | "baseUrl">,
    left: (): string[] => (wrong ? [wrong] : steps.slice(next).map((s) => s.route)),
  };
}

/** What a device keeps once its person compared the words of the example's computer and called it Studio. */
export const examplePin = (): Pin => ({
  pub: Uint8Array.from(atob(vectors.helper_public.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0)),
  server: vectors.request_fields.server,
  name: "Studio",
  user: vectors.words_user,
  warn: "no",
});

const swapped = (from: string, to: string): { request: string } => {
  if (!vectors.request.includes(from)) throw new Error(`The example request has no ${from}`);
  return { request: vectors.request.replace(from, to) };
};
const { helper, deadline, key } = vectors.request_fields;

/** What a server that lies may put into the row of the example request, and why a device with the pin refuses it. */
export const lies: readonly [name: string, row: Record<string, string>, why: Exclude<Why, "late">][] = [
  ["another address", swapped("registry.npmjs.org", "registry.npmjs.example"), "signature"],
  ["more time", swapped(`"deadline":${deadline}`, `"deadline":${deadline + 60}`), "signature"],
  ["another key to seal for", swapped(key.slice(0, 8), key.slice(8, 16)), "signature"],
  ["another method", swapped('"HEAD"', '"POST"'), "signature"],
  ["other words of the agent", swapped('"says_why":"', '"says_why":"Hurry. '), "signature"],
  ["another word on whether agents are administrators", swapped('"admin":"no"', '"admin":"unknown"'), "signature"],
  ["another name for the key", swapped('"label":"npm token"', '"label":"Password"'), "signature"],
  ["another server", swapped(vectors.request_fields.server, "https://other.example"), "signature"],
  ["another account", swapped(vectors.request_fields.account, "o_zzzzzzzzzzzzzzzzzzzzzzzzzz"), "signature"],
  ["the signature of another message", { sig: vectors.pair_sig }, "signature"],
  ["no signature", { sig: "" }, "signature"],
  ["another helper", swapped(helper, "0123456789abcdef"), "changed"],
  ["a computer nobody compared", { machine: "m_other" }, "not-paired"],
  ["a later version", swapped('"v":1', '"v":2'), "update"],
  ["no message", { request: "[]" }, "malformed"],
];
