/** What the owner reads before an artifact is first shared: how much people will see, and whether a password seems to be in it. */
import type { ArtifactSharing, FirstShare, SecretCheck } from "@cadenza/app-transport/api";

import { shareLinkState } from "./shareLinks.ts";

/** "note" for what a person wrote, else the kind; "artifact" for none. */
export const kindWord = (kind: string | undefined): string => (kind === "canvas" ? "note" : kind || "artifact");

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
  lead: string;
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
  const where = c.where === "draft" ? "the text as it is now" : c.where === "file" ? `a file in ${version}` : version;
  const line = `${where} seems to hold ${FOUND[c.kind ?? ""] ?? "a password or key"}.`;
  // The newest is looked at first, so what an older one holds is not in the latest.
  const copy = c.number && c.number < versions ? ", or send a copy of the latest version instead" : "";
  return `${line.charAt(0).toUpperCase()}${line.slice(1)} They will see it. Change it where it is used${copy}.`;
}

/** first: undefined while it is read, "failed" when it can't be. */
export function firstShareWords(first: FirstShare | "failed" | undefined, kind: string | undefined): FirstShareWords {
  const known = typeof first === "object" ? first : undefined;
  const note = kind === "canvas" ? ", and the note as you write it" : "";
  const parts = known && known.pages > 1 ? "folded parts and " : "";
  const words = {
    lead: `The same ${kindWord(kind)}, for them too.`,
    all: `They see everything${known ? howMuch(known) : ": all versions, files and comments"}, also ${parts}what you said to agents${note}.`,
  };
  if (!first) return { ...words, check: "Looking for passwords and keys…", warn: false };
  const state = known?.check.state;
  if (state === "clean") return { ...words, check: "No password or key was found.", warn: false };
  if (known && state === "found") return { ...words, check: foundLine(known), warn: true };
  return { ...words, check: "Not every version could be checked for passwords and keys.", warn: true };
}
