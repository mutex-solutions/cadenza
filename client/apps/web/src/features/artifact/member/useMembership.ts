/** Whether the artifact on screen is somebody else's, and what you may do with it. */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { heardHas, isOriginal, watchMembership, type Membership } from "@cadenza/app-state";
import type { ArtifactSharing, LibraryItem } from "@cadenza/app-transport/api";
import { fileResolver } from "../../../app/files.ts";
import { useServices } from "../../../app/services.tsx";

export interface Member extends Membership {
  /** The others in it; undefined until the server said. */
  people?: ArtifactSharing["people"];
}

type Roster = Pick<ArtifactSharing, "people" | "links">;
type Asked = { roster?: Roster; member?: Member; count?: number; answering?: string; links?: number } | undefined;

/** Gives the id a file has to be asked for with: that of somebody else's artifact, nothing for your own. */
export const FilesOf = createContext<(() => Promise<string | undefined>) | undefined>(undefined);

/**
 * Resolves files for the screen: those of somebody else's artifact open only through it. again: by a new link, as what
 * the one remembered gave didn't come.
 */
export function useFileLinks(): (sha256: string, name?: string, again?: boolean) => Promise<string> {
  const { client, resolveFile, newLink } = useServices();
  const of = useContext(FilesOf);
  return useMemo(() => {
    // One that starts anew remembers no link.
    const anew: typeof resolveFile = newLink ?? ((...asked) => fileResolver(client)(...asked));
    return async (sha256, name, again) => (again ? anew : resolveFile)(sha256, name, await of?.());
  }, [of, client, resolveFile, newLink]);
}

/** Whose the artifact on screen is. */
interface Whose {
  /** The membership check has heard that this server supports sharing. */
  shares: boolean;
  roster?: Roster;
  /** Set on somebody else's. It stays after the artifact closed, so the page can say whose it was. */
  member?: Member;
  /** How many can open it, its owner too; undefined until the server said. */
  count?: number;
  /** How many of its share links still let people in. */
  links?: number;
  answering: string;
  /** Nobody said yet whose it is: it is called neither yours nor somebody else's. */
  pending: boolean;
  /** Pending on a server that can share it: until it says so, you may not be the one to answer or comment. */
  unsure: boolean;
  /** It is certain whose it is. */
  known: boolean;
  /** Why the server didn't say, the last time it was asked. */
  error?: unknown;
  /** Asks the server again. */
  ask: (agents?: boolean) => void;
  filesOf: () => Promise<string | undefined>;
}

export function useMembership(id: string, listed: LibraryItem | undefined, machine?: string): Whose {
  const { client, onChange } = useServices();
  const [asked, setAsked] = useState<Asked>();
  const [error, setError] = useState<unknown>();
  const [shares, setShares] = useState(() => heardHas(client, "share"));
  const watch = useRef<ReturnType<typeof watchMembership>>(undefined);
  const ask = useCallback((agents?: boolean) => {
    if (agents !== undefined) setAsked((old) => (old?.member ? { ...old, member: { ...old.member, agents } } : old));
    watch.current?.ask();
  }, []);
  useEffect(() => {
    const current = watchMembership(
      { client, id, onChange },
      (got) => {
        setAsked(got);
        setError(undefined);
      },
      setError,
      () => setShares(true),
    );
    watch.current = current;
    return current.stop;
  }, [client, id, onChange]);
  const row = listed && isOriginal(listed) ? listed : undefined;
  const role = row?.role;
  const from = row?.from;
  const [seen, setSeen] = useState<Member>();
  useEffect(() => {
    if (role && from) setSeen({ role, owner: from });
  }, [role, from]);
  const member = asked ? asked.member : (seen ?? (role && from ? { role, owner: from } : undefined));
  const theirs = !!member;
  const filesOf = useCallback(async () => (theirs || (await watch.current?.answer())?.member ? id : undefined), [theirs, id]);
  // A known machine lets an owner work offline, but never overrides a sharing check in progress.
  const offlineOwner = machine && error && shares === undefined;
  const pending = !asked && !member && !listed && !offlineOwner && shares !== false;
  return {
    member,
    roster: asked?.roster,
    count: asked?.count,
    links: asked?.links,
    answering: asked?.answering ?? "",
    pending,
    unsure: pending && (!!error || !!shares),
    shares: !!shares,
    known: theirs || !!asked || !!listed || !pending,
    error: pending || member || shares ? error : undefined,
    ask,
    filesOf,
  };
}
