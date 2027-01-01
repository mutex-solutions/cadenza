/** What this page holds of settings sync beside the choice itself, and what of it the browser keeps. */
import type { JoinMode, Stamps } from "@cadenza/app-state";
import type { Category } from "./settingsHere.ts";

// A first answer belongs to one choice and source, including automatic retries until its category succeeds.
export interface Session {
  offered?: string;
  signed?: string | null;
  owner?: string;
  prepare?: { mode: JoinMode; added?: Category; was: Record<Category, Stamps>; now: number };
  answers?: Partial<Record<Category, JoinMode>>;
  /** Categories turned on while an answer waits: whose settings to use for them is asked once it is settled. */
  later?: Category[];
  attempt?: symbol;
  completed?: symbol;
  joining?: boolean;
}

/** The part that is kept with the choice while an answer waits. */
export type Stored = Pick<Session, "answers" | "prepare" | "owner" | "later">;

/** What is kept beside the choice: see people and stoppedAt in settingsSync.ts. */
export interface Kept {
  owner?: string;
  pending?: Stored;
  people?: Record<string, string>;
  stoppedAt?: string;
}

/** Whether an answer hasn't been carried out everywhere yet. */
export const waits = ({ prepare, answers }: Session) => !!prepare || Object.keys(answers ?? {}).length > 0;
