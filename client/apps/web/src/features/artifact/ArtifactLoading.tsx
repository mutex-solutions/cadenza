// The page before a version can be read.
import { useEffect } from "react";
import { closedWords, needsUpdate } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useServices, useSync } from "../../app/services.tsx";
import { screenWaits } from "../../app/staleChunks.ts";
import type { Member } from "./member/useMembership.ts";
import { WordsLeft } from "./cards/WordsLeft.tsx";
import { ClosedNoteLine } from "./note/ClosedNoteLine.tsx";

/** Whether this server gave no answer and is still away: the page asks again by itself once it is back. Another source has its own line. */
function useServerAway(error: unknown): boolean {
  const { source } = useServices();
  const up = useSync((s) => s.connection === "live" || s.connection === "polling");
  return !source && !up && error instanceof ApiError && error.offline;
}

export function ArtifactLoading({
  id,
  member,
  error,
  retry,
  last,
}: {
  id: string;
  member?: Member;
  error: unknown;
  retry: () => void;
  /** The artifact as this page last showed it, before it closed. */
  last?: ThreadView;
}) {
  const closed = member && closedWords(member.owner);
  const away = useServerAway(error);
  useEffect(() => (away ? screenWaits() : undefined), [away]);
  return error ? (
    <div className="cz-col">
      {error instanceof ApiError && error.kind === "not_found" ? (
        <>
          <div className="cz-gone" role="alert">
            <b>{closed?.title ?? "No longer available"}</b>
            <span>{closed?.message ?? "It was deleted, or it isn't shared with you."}</span>
          </div>
          {last && <WordsLeft view={last} owner={member?.owner} />}
        </>
      ) : needsUpdate(error) ? (
        <ErrorText error={S.member.oldPage} onRetry={() => location.reload()} retryLabel={S.member.reload} />
      ) : (
        <ErrorText error={error} onRetry={retry} />
      )}
      <ClosedNoteLine id={id} />
      <Link to="/" className="btn cz-gone-back">
        Back to the library
      </Link>
    </div>
  ) : (
    <p className="cz-muted cz-col">Loading…</p>
  );
}
