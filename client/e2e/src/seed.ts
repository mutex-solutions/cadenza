import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { Machine, type CliResult } from "./agent.ts";
import type { Owner } from "./owner.ts";
import { seedOwnArtifacts } from "./seed-own.ts";
import type { SeededHost } from "./seed-share.ts";
import { repoRoot } from "./paths.ts";
import { artifacts, requests, sessions, type ArtifactKey, type ArtifactSeed, type MachineName, type OwnKey } from "./scenario.ts";

/** What the seed made: real ids for the scenario's keys, and the machines to post more from. */
export interface Seeded {
  readonly machines: Record<MachineName, Machine>;
  /** Thread (artifact) id for each seeded artifact key. */
  readonly ids: Record<string, string>;
  /** Question id for each artifact that asked or wants a review. */
  readonly questions: Record<string, string>;
  /** Your own artifacts; empty until the server has the owner-artifact endpoints. */
  readonly own: Partial<Record<OwnKey, string>>;
  /** The share host, with a public copy of u1 one version behind (per worker; none on a mode stack). */
  readonly host?: SeededHost;
  /** Posts one more artifact as its session, e.g. one that "arrives" during a test. */
  post(key: string, seed: ArtifactSeed): Promise<string>;
}

/** The seed of a server without the scenario's agents. */
export const emptySeed: Seeded = {
  machines: {} as Seeded["machines"],
  ids: {},
  questions: {},
  own: {},
  post: () => Promise.reject(new Error("this server has no agent sessions")),
};

interface PostOutput {
  thread: string;
  post: string;
  question?: string;
}

/** Seeds the scenario through the real CLI (agents) and the real API (owner). */
export async function seedScenario(serverUrl: string, owner: Owner, dir: string): Promise<Seeded> {
  const [vm0, macbook] = await Promise.all([Machine.pair(serverUrl, owner, "vm0", dir), Machine.pair(serverUrl, owner, "macbook", dir)]);
  const machines = { vm0, macbook };
  const ids: Record<string, string> = {};
  const questions: Record<string, string> = {};
  const post = async (key: string, seed: ArtifactSeed) => {
    const out = await postArtifact(machines, seed);
    ids[key] = out.thread;
    if (out.question) questions[key] = out.question;
    return out.thread;
  };
  for (const [key, seed] of Object.entries(artifacts)) await post(key, seed);
  for (const r of requests) await askToRead(machines, r.session, ids[r.artifact as ArtifactKey]!, r.reason);
  const own = await seedOwnArtifacts(owner);
  return { machines, ids, questions, own, post };
}

/** Posts one seeded artifact as its session, with its question and done state. */
export async function postArtifact(machines: Record<MachineName, Machine>, seed: ArtifactSeed): Promise<PostOutput> {
  const s = sessions[seed.session];
  const m = machines[s.machine];
  const data = { ...(await exampleData(seed.template)), ...seed.data };
  const args = ["post", "--new", "--title", seed.title, "--template", seed.template, "--data", JSON.stringify(data)];
  const out = await m.json<PostOutput>(s, seed.review ? [...args, "--review"] : args);
  if (seed.ask) {
    const choices = seed.ask.choices.flatMap((c) => ["--choice", c]);
    const asked = await m.json<{ question: string }>(s, ["ask", seed.ask.text, ...choices, "--artifact", out.thread, "--about", out.post]);
    out.question ??= asked.question;
  }
  if (seed.done) await m.json(s, ["done", "--thread", out.thread, "--summary", "Ready for your review"]);
  return out;
}

/** `cadenza open` on something outside the level asks the owner and exits 2 (waiting). */
async function askToRead(machines: Record<MachineName, Machine>, key: keyof typeof sessions, id: string, reason: string) {
  const s = sessions[key];
  const r: CliResult = await machines[s.machine].run(s, ["open", id, "--reason", reason]);
  if (r.code !== 2) throw new Error(`cadenza open ${id} as ${key} should wait for the owner (exit 2), got ${r.code}: ${r.stderr}`);
}

/** A built-in template's example data without its file slots (the seed attaches no files). */
export async function exampleData(template: string): Promise<Record<string, unknown>> {
  const path = join(repoRoot, "internal", "template", "builtin", `${template}.json`);
  const def = JSON.parse(await readFile(path, "utf8")) as { slots: { name: string; block: string }[]; example: Record<string, unknown> };
  const fileSlots = new Set(def.slots.filter((s) => ["image", "video", "gallery", "file"].includes(s.block)).map((s) => s.name));
  return Object.fromEntries(Object.entries(def.example).filter(([k]) => !fileSlots.has(k)));
}
