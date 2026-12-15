import { agentInitials, agentLabel, repoName, shortAgo, shortSession, type SessionBlock } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";

/** An agent session's heading: badge, agent, repo, short id and when. The repo shows only that session. */
export function SessionHead({ head, now }: { head: NonNullable<SessionBlock["head"]>; now: number }) {
  const { library } = useServices();
  return (
    <div className="sess-h">
      <span className="agent" data-agent={head.agent} aria-hidden="true">
        {agentInitials(head.agent)}
      </span>
      <b>{agentLabel(head.agent)}</b>
      {head.repo && (
        <button
          type="button"
          className="repo"
          title={S.library.sessionFilter}
          onClick={() => library.setFilters((f) => ({ ...f, session: head.sessionId }))}
        >
          {repoName(head.repo)}
        </button>
      )}
      <span className="when">
        {shortSession(head.sessionId)} · {shortAgo(head.at, now)}
      </span>
    </div>
  );
}
