import { useEffect, useState } from "react";
import { attachable, attachArtifactWords, type KeptArtifact, type Membership } from "@cadenza/app-state";
import { useApp } from "../../../context";
import { Cell } from "../../../ui/Cell";
import { CellGroup } from "../../../ui/CellGroup";
import { Field } from "../../../ui/Field";
import { LinkButton } from "../../../ui/LinkButton";
import { Note } from "../../../ui/Note";
import { Sheet } from "../../../ui/Sheet";

const TYPING_MS = 250;

/** Picks one note or upload to go with an answer or a comment. */
export function ArtifactPicker(props: {
  /** The artifact the words are on. */
  to: string;
  owner?: Membership["owner"];
  /** Attached already. */
  taken: readonly string[];
  onPick: (a: KeptArtifact) => void;
  onClose: () => void;
}) {
  const { client } = useApp();
  const { to, owner } = props;
  const [q, setQ] = useState("");
  const [found, setFound] = useState<Awaited<ReturnType<typeof attachable>>>();
  const [error, setError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let live = true;
    const ask = () =>
      attachable(client, to, q, owner).then(
        (list) => {
          if (!live) return;
          setFound(list);
          setError(false);
        },
        () => live && setError(true),
      );
    const timer = setTimeout(() => void ask(), q ? TYPING_MS : 0);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, to, q, owner, attempt]);
  const rows = found?.filter((a) => !props.taken.includes(a.id));
  return (
    <Sheet visible title={attachArtifactWords.action} onClose={props.onClose} testID="artifact-picker">
      <Note>{attachArtifactWords.from(owner)}</Note>
      <Field label="Search" value={q} onChangeText={setQ} autoCorrect={false} testID="artifact-search" />
      {error ? (
        <>
          <Note tone="error">Could not load notes and uploads.</Note>
          <LinkButton label="Try again" onPress={() => setAttempt((n) => n + 1)} />
        </>
      ) : null}
      {!rows && !error ? <Note>Loading…</Note> : null}
      {rows?.length === 0 ? <Note tone="done">{q.trim() ? "Nothing found" : attachArtifactWords.none(owner)}</Note> : null}
      {rows?.length ? (
        <CellGroup>
          {rows.map((a) => {
            const title = a.title || "Untitled";
            const upload = a.kind === "upload";
            return (
              <Cell
                key={a.id}
                role="menuitem"
                title={title}
                titleLines={2}
                icon={upload ? "upload" : "canvas"}
                accessibilityLabel={`${title}, ${upload ? "upload" : "note"}`}
                onPress={() => props.onPick(a)}
              />
            );
          })}
        </CellGroup>
      ) : null}
    </Sheet>
  );
}
