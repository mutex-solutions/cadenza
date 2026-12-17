// A running mode stack (scripts/modes/<mode>.sh) as the suite's server,
// chosen with CADENZA_E2E_MODE=local|public|hosted. The stack's state folder
// (CADENZA_E2E_STACK, default ~/.cache/cadenza-build/modes/<mode>) holds its
// web and API addresses, credentials.env and the seeded ids.
import { existsSync, readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { createClient } from "@cadenza/app-transport";
import { Machine } from "../agent.ts";
import type { Owner } from "../owner.ts";
import { postArtifact, type Seeded } from "../seed.ts";
import type { ArtifactSeed, MachineName } from "../scenario.ts";
import { readCredentials } from "./credentials.ts";

export type StackMode = "local" | "public" | "hosted";

/** The mode under test, or undefined when each worker starts its own server. */
export const stackMode = parseMode(process.env.CADENZA_E2E_MODE);

/** One running stack: where it is and how to act as its owner. */
export interface Stack {
  readonly mode: StackMode;
  readonly dir: string;
  readonly web: string;
  readonly api: string;
  readonly creds: Record<string, string>;
}

function parseMode(v: string | undefined): StackMode | undefined {
  if (!v) return undefined;
  if (v === "local" || v === "public" || v === "hosted") return v;
  throw new Error(`CADENZA_E2E_MODE must be local, public or hosted, not ${v}`);
}

/** Reads the stack's state folder; fails with the command to run if it is not up. */
export function loadStack(mode: StackMode): Stack {
  const dir = process.env.CADENZA_E2E_STACK ?? join(homedir(), ".cache", "cadenza-build", "modes", mode);
  if (!existsSync(join(dir, "stack.json"))) throw new Error(`no ${mode} stack in ${dir}: run scripts/modes/${mode}.sh first`);
  const read = (name: string) => readFileSync(join(dir, name), "utf8").trim();
  return { mode, dir, web: read("web_url"), api: read("api_url"), creds: readCredentials(join(dir, "credentials.env")) };
}

/** The owner, with the session token the mode script saved. */
export function stackOwner(stack: Stack): Owner {
  const token = stack.creds["OWNER_TOKEN"];
  if (!token) throw new Error(`OWNER_TOKEN is missing from ${stack.dir}/credentials.env`);
  return { token, client: createClient({ baseUrl: stack.api, token: () => token }) };
}

interface StackJson {
  machines: MachineName[];
  ids: Record<string, string>;
  questions: Record<string, string>;
  own: Seeded["own"];
}

/** What the mode script seeded, with its paired machines ready to post more. */
export function stackSeed(stack: Stack): Seeded {
  const json = JSON.parse(readFileSync(join(stack.dir, "stack.json"), "utf8")) as StackJson;
  const machines = Object.fromEntries(json.machines.map((n) => [n, Machine.attach(n, stack.dir)])) as Record<MachineName, Machine>;
  const ids = { ...json.ids };
  const questions = { ...json.questions };
  const post = async (key: string, seed: ArtifactSeed) => {
    const out = await postArtifact(machines, seed);
    ids[key] = out.thread;
    if (out.question) questions[key] = out.question;
    return out.thread;
  };
  return { machines, ids, questions, own: json.own, post };
}
