import { Suspense, useContext, useState, useSyncExternalStore, type ReactNode } from "react";
import { attachArtifactWords, artifactsText, keptArtifacts, MAX_ARTIFACTS, type KeptArtifact } from "@cadenza/app-state";
import { lazy } from "../../../app/lazy.ts";
import { subscribeAnswers, useAnswers } from "../cards/answers.ts";
import { WritersContext } from "../writers.ts";
import { AttachRow } from "./AttachRow.tsx";
import type { Attached } from "./useAttached.ts";

const ArtifactPicker = lazy(() => import("./ArtifactPicker.tsx").then((m) => ({ default: m.ArtifactPicker })));

/** One Attach row. Keep anything that can't go with the queue in sight until the sender removes it. */
export function Attachments({
  keepAs,
  off,
  attached,
  needsWords,
  said,
  computer,
  onChange,
  children,
}: {
  keepAs: string;
  off: boolean;
  attached: Attached;
  needsWords: boolean;
  said?: string;
  /** No computer for a queued comment: artifacts can't go with it. */
  computer?: string;
  onChange: () => void;
  children: ReactNode;
}) {
  const { attachTo, owner } = useContext(WritersContext);
  const answers = useAnswers();
  const list = keptArtifacts({ artifacts: useSyncExternalStore(subscribeAnswers, () => answers.read(keepAs).artifacts) });
  const [picking, setPicking] = useState(false);
  const adds = !!attachTo && computer !== undefined;
  const keep = (next: KeptArtifact[]) => {
    answers.keep(keepAs, { ...answers.read(keepAs), artifacts: artifactsText(next), failed: undefined });
    onChange();
  };
  const picker = adds && (
    <span className="cz-attach-artifact">
      {attachArtifactWords.or}{" "}
      <button
        type="button"
        className="cz-link"
        aria-label={attachArtifactWords.action}
        disabled={off || list.length >= MAX_ARTIFACTS}
        onClick={() => setPicking(true)}
      >
        {attachArtifactWords.artifact}
      </button>
    </span>
  );
  return (
    <>
      <AttachRow attached={attached} off={off} needsWords={needsWords} said={said} picker={picker} />
      {adds && list.length >= MAX_ARTIFACTS && <p className="cz-hint">{attachArtifactWords.tooMany}</p>}
      {list.length > 0 && (
        <ul className="cz-att-file-list cz-artifacts">
          {list.map((a) => (
            <li key={a.id} className="cz-att-file">
              <span className="cz-att-file-text">
                <b title={a.title}>{a.title || "Untitled"}</b>
              </span>
              <button
                type="button"
                className="cz-icon-btn"
                aria-label={attachArtifactWords.remove(a.title)}
                disabled={off}
                onClick={() => keep(list.filter((x) => x.id !== a.id))}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      {children}
      {list.length > 0 && (
        <p className="cz-hint" role="status">
          {computer === undefined ? attachArtifactWords.notTogether : attachArtifactWords.reads(list, computer)}
        </p>
      )}
      {picking && adds && (
        <Suspense fallback={null}>
          <ArtifactPicker
            to={attachTo}
            owner={owner}
            taken={list.map((a) => a.id)}
            onClose={() => setPicking(false)}
            onPick={(a) => {
              keep([...list, a]);
              setPicking(false);
            }}
          />
        </Suspense>
      )}
    </>
  );
}
