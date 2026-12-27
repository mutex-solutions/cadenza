/** The calls about keys as a server answers them, for the tests of the screens. No real key is here, and none may be. */
import { ApiError, type Client } from "@cadenza/app-transport";
import { keyEndpoints, type KeyEndpointName } from "@cadenza/app-transport/keysApi";
import transcripts from "../testdata/transcripts.json";
import vectors from "../testdata/vectors.json";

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
