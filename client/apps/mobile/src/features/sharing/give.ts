/** What every step of Share works with. */
import type { ShareCopies, ShareSource } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";

export interface GiveProps {
  id: string;
  here: ShareSource;
  data: ShareCopies;
  /** The version to give; omitted means the latest. */
  version?: number;
  /** The latest version there is. */
  latest?: number;
  /** A page as a change of it answered: in force at once, before everything is read again. */
  onPut: (copy: SentCopy) => void;
  /** Something was given, changed or taken back: read it all again. */
  onChanged: () => void;
}

/** The version to give, in words: "version 3", "version 1 of 3" when it is not the newest. */
export function versionWords(version: number | undefined, latest: number | undefined): string {
  if (version !== undefined && latest !== undefined && version < latest) return `version ${version} of ${latest}`;
  const shown = version ?? latest;
  return shown ? `version ${shown}` : "the newest version";
}
