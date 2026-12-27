import { useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { attachable, attachArtifactWords, type KeptArtifact, type Membership } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { Dialog } from "../ui/Dialog.tsx";
import "./artifactPicker.css";

const TYPING_MS = 250;

/** Picks one note or upload to go with an answer or a comment. Outside the form it was opened from, so Enter sends nothing. */
export function ArtifactPicker({
  to,
  owner,
  taken,
  onPick,
  onClose,
}: {
  to: string;
  owner?: Membership["owner"];
  /** Attached already. */
  taken: readonly string[];
  onPick: (a: KeptArtifact) => void;
  onClose: () => void;
}) {
  const { client } = useServices();
  const [q, setQ] = useState("");
  const [found, setFound] = useState<KeptArtifact[]>();
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let live = true;
    const ask = () =>
      attachable(client, to, q, owner).then(
        (list) => {
          if (!live) return;
          setFound(list);
          setError(null);
        },
        (e: unknown) => live && setError(e),
      );
    const timer = setTimeout(() => void ask(), q ? TYPING_MS : 0);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, to, q, owner, attempt]);
  const again = useCallback(() => setAttempt((n) => n + 1), []);
  const rows = found?.filter((a) => !taken.includes(a.id));
  const none = q.trim() ? "Nothing found" : attachArtifactWords.none(owner);
  const said = rows ? (rows.length ? attachArtifactWords.count(rows.length) : none) : error ? "" : "Loading…";
  return createPortal(
    <Dialog title={attachArtifactWords.action} onClose={onClose}>
      <p className="cz-hint">{attachArtifactWords.from(owner)}</p>
      <input
        type="search"
        className="cz-field"
        aria-label="Search"
        placeholder="Search"
        value={q}
        data-autofocus
        onChange={(e) => setQ(e.target.value)}
      />
      <ErrorText error={error} onRetry={again} />
      {/* There from the start, so that what a search found is read out. The list itself shows how many. */}
      <p className={rows?.length || !said ? "sr-only" : "cz-hint"} role="status">
        {said}
      </p>
      <ul className="cz-pick-artifact">
        {rows?.map((a) => (
          <li key={a.id}>
            <button type="button" onClick={() => onPick(a)}>
              {a.title || "Untitled"}
            </button>
          </li>
        ))}
      </ul>
    </Dialog>,
    document.body,
  );
}
