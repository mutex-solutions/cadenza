import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { heardHas, isOriginal, watchMembership, type Membership, type RowItem } from "@cadenza/app-state";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { useApp, useSync } from "../../../context";

export interface Member extends Membership {
  /** The others in it; undefined until the server said. */
  people?: ArtifactSharing["people"];
  /** Why the server didn't say so when it was last asked. */
  failed?: unknown;
}

/** What the server last said about one artifact: nothing in member when it is your own. */
interface Said {
  roster?: Pick<ArtifactSharing, "people" | "links">;
  id: string;
  member?: Member;
  /** How many can open it, its owner too. */
  count?: number;
  answering?: string;
}

interface Whose {
  roster?: Pick<ArtifactSharing, "people" | "links">;
  /** Set on somebody else's. It stays after it closed, so the page can say whose it was. */
  member?: Member;
  /** How many can open it, its owner too, once that is known. */
  count?: number;
  answering?: string;
  /** Neither the phone nor the server has said yet whose it is: nothing is offered but reading. */
  pending: boolean;
  /** Pending, and the server didn't answer: what the phone has is there to read, and it is asked again by itself. */
  unsure: boolean;
  /** Keep a confirmed switch change even if the next read fails. */
  ask: (agents?: boolean) => void;
}

/** Whether the artifact on screen is somebody else's, and what you may do with it. */
export function useMembership(id: string, row: RowItem | undefined): Whose {
  const { client, sync } = useApp();
  const [heard, setSaid] = useState<Said>();
  const said = heard?.id === id ? heard : undefined;
  const [missed, setMissed] = useState<{ id: string; why: unknown }>();
  const failed = missed?.id === id ? missed.why : undefined;
  const again = useRef<() => void>(undefined);
  useEffect(() => {
    const watch = watchMembership(
      { client, id, onChange: sync.onChange },
      (now) => {
        setSaid({ id, ...now });
        setMissed(undefined);
      },
      (why) => setMissed({ id, why }),
    );
    again.current = watch.ask;
    return watch.stop;
  }, [client, sync, id]);
  const role = row && isOriginal(row) ? row.role : undefined;
  const from = row?.from;
  const listed = useMemo<Member | undefined>(() => (role && from ? { role, owner: from } : undefined), [role, from]);
  const known = said ? said.member : listed;
  const member = useMemo(() => known && { ...known, failed }, [known, failed]);
  // The inbox, which the phone keeps, lists only your own.
  const yours = useSync().inbox.some((t) => t.id === id);
  const pending = !said && !row && !yours && heardHas(client, "share") !== false;
  const ask = useCallback(
    (agents?: boolean) => {
      if (agents !== undefined) setSaid((old) => (old?.id === id && old.member ? { ...old, member: { ...old.member, agents } } : old));
      again.current?.();
    },
    [id],
  );
  return {
    member,
    roster: said?.roster,
    count: said?.count,
    answering: said?.answering,
    pending,
    unsure: pending && failed !== undefined,
    ask,
  };
}
