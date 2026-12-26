/** What the owner reads before an artifact is first shared: how much people will see, and whether a password seems to be in it. */
import type { ArtifactSharing, FirstShare, SecretCheck } from "@cadenza/app-transport/api";

import { shareLinkState } from "./shareLinks.ts";

/** Nobody is in, nobody is invited and no link lets anybody in: the next one is the first. */
export const neverShared = (s: Pick<ArtifactSharing, "people" | "links">): boolean =>
  !s.people.length && !s.links.some((link) => shareLinkState(link) === "active");

const many = (n: number, one: string): string => `${n} ${one}${n === 1 ? "" : "s"}`;

function howMuch(f: FirstShare): string {
  const parts = [
    f.versions > 1 && many(f.versions, "version"),
    f.pages > 1 && many(f.pages, "page"),
    f.files > 0 && many(f.files, "file"),
    f.comments > 0 && many(f.comments, "comment"),
  ].filter((p) => p !== false);
  if (!parts.length) return "";
  const last = parts.pop();
  return `: ${parts.length ? `all ${parts.join(", ")} and ` : ""}${last}`;
}

export interface FirstShareWords {
  all: string;
  /** What looking for passwords came to: always there, so that nothing moves when the answer comes. */
  check: string;
  /** The check found something, or did not look at everything. */
  warn: boolean;
}

const FOUND: Record<string, string> = {
  "private-key": "a private key",
  "api-key": "an API key",
  "secret-file": "a file with passwords or keys",
};

function foundLine({ check: c, versions }: { check: SecretCheck; versions: number }): string {
  const version = c.number ? `version ${c.number}` : "an older version";
  const where = c.where === "draft" ? "your draft" : c.where === "file" ? `a file in ${version}` : version;
  const line = `${where} seems to contain ${FOUND[c.kind ?? ""] ?? "a password or key"}.`;
  const said = `${line.charAt(0).toUpperCase()}${line.slice(1)}`;
  // A draft is not shared: they see it once it is a version.
  if (c.where === "draft") return `${said} Remove it before you share, and change it wherever it's used.`;
  // The newest is looked at first, so what an older one holds is not in the latest.
  const copy = c.number && c.number < versions ? ", or send a copy of the latest version instead" : "";
  return `${said} They'll see it. Change it wherever it's used${copy}.`;
}

/** first: undefined while it is read, "failed" when it can't be. */
export function firstShareWords(first: FirstShare | "failed" | undefined): FirstShareWords {
  const known = typeof first === "object" ? first : undefined;
  const much = known ? howMuch(known) || ": every version" : ": every version, file and comment";
  const parts = known && known.pages > 1 ? "collapsed sections, " : "";
  const words = {
    all: `People you share with see everything${much}, ${parts}your answers to agents, and later changes.`,
  };
  if (!first) return { ...words, check: "Checking for passwords and keys…", warn: false };
  const state = known?.check.state;
  if (state === "clean") return { ...words, check: "No passwords or keys found.", warn: false };
  if (known && state === "found") return { ...words, check: foundLine(known), warn: true };
  return { ...words, check: "Couldn't check every version for passwords and keys.", warn: true };
}
