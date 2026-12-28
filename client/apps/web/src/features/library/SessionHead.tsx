import { agentLabel, agentMark, repoName, shortAgo, shortSession, type SessionBlock } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { StartIcon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Mark } from "./RowText.tsx";
import { WaitLine } from "./WaitLine.tsx";

export interface SessionHeadProps {
  block: SessionBlock;
  head: NonNullable<SessionBlock["head"]>;
  now: number;
}

/**
 * An agent session's heading: its mark, agent, repo, short id and when, then what waits inside. The repo shows only that
 * session; an old session's heading opens and folds its rows instead.
 */
export function SessionHead({ block, head, now }: SessionHeadProps) {
  const { library } = useServices();
  const repo = head.repo && repoName(head.repo);
  const line = (
    <>
      <Mark of={agentMark(head.agent)} />
      <b>{agentLabel(head.agent)}</b>
      {repo &&
        (block.old ? (
          <span className="repo">{repo}</span>
        ) : (
          <button
            type="button"
            className="repo"
            title={S.library.sessionFilter}
            onClick={() => library.setFilters((f) => ({ ...f, session: head.sessionId }))}
          >
            {repo}
          </button>
        ))}
      <span className="when">
        <span aria-hidden="true">{shortSession(head.sessionId)} · </span>
        {shortAgo(head.at, now)}
      </span>
    </>
  );
  const waits = block.waits && <WaitLine waits={block.waits} />;
  if (!block.old)
    return (
      <>
        <div className="sess-h">{line}</div>
        {waits}
      </>
    );
  return (
    <button type="button" className="sess-fold" aria-expanded={!!block.open} onClick={() => library.toggleBox(block.key)}>
      <span className="sess-h">
        <StartIcon name="chev" size={14} />
        {line}
      </span>
      {waits}
    </button>
  );
}
