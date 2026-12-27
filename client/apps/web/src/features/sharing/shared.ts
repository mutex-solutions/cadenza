import type { SentCopy } from "@cadenza/app-transport/api";

/** What the Share dialog is about, as each of its views needs it. */
export interface Shared {
  id: string;
  title: string;
  showPeople?: boolean;
  /** The artifact's own link, for people who already have access. */
  link: string;
  /** The version on screen; omitted shares the latest. */
  version?: number;
  /** The latest version there is to share. */
  latest?: number;
  /** A line about what is given, e.g. that it is every page. */
  note?: string;
  /** What it is: canvas, upload, plan and so on. */
  kind?: string;
  /** Which agents can read it, in a few words. */
  agents?: string;
  /** Opens another dialog about the artifact in place of Share. */
  onDialog?: (name: "who" | "trace") => void;
  /** Reads the copies again, after one was made or changed. */
  reload: () => void;
  /** Shows a copy as a change of it answered, before the copies are read again. */
  put: (copy: SentCopy) => void;
}
