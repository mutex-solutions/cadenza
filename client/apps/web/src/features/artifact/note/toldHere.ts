// The versions this browser told about: whose lines another's took the place of is said once. Numbers and ids only.
import type { NoteHold } from "@cadenza/app-state";
import { read, TOLD_KEY, write } from "../../../app/kept.ts";

const MOST_NOTES = 1000;

type Told = [note: string, versions: number[], since?: number, missed?: number][];

function all(): Told {
  try {
    const told = JSON.parse(read(TOLD_KEY) ?? "[]") as unknown;
    return Array.isArray(told) ? (told as Told) : [];
  } catch {
    return [];
  }
}

/** The hold leaves out what this browser told already, in any tab. */
export function knowTold(hold: NoteHold): NoteHold {
  const mine = all().find(([note]) => note === hold.artifactId);
  if (mine) hold.told.know({ told: mine[1], since: mine[2], missed: mine[3] ?? undefined });
  return hold;
}

/** The person has the note before them, and what was said of this version; 0 is a strip that named none. */
export function keepTold(hold: NoteHold, version?: number): void {
  const id = hold.artifactId;
  if (!id) return;
  knowTold(hold).told.add(version);
  const { told = [], since = 0, missed } = hold.told.snapshot();
  write(TOLD_KEY, JSON.stringify([...all().filter(([note]) => note !== id), [id, told, since, missed]].slice(-MOST_NOTES)));
}
