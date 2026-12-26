import { useEffect, useState } from "react";
import { leaveOriginal, leaveWords, type Membership } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { ConfirmSheet } from "../../ui/ConfirmSheet";

/** Asks before you leave somebody else's artifact: there is no Undo, only a new invitation lets you in again. */
export function LeaveSheet(props: {
  source: string;
  artifact: (Membership & { id: string; title: string }) | null;
  onClose: () => void;
  /** You are out. */
  onLeft?: () => void;
}) {
  const { sources, toast } = useShell();
  const { source, artifact } = props;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const id = artifact?.id;
  useEffect(() => setError(""), [id]);

  async function leave() {
    const conn = sources.conns[source];
    if (!artifact || !conn) return;
    setBusy(true);
    setError("");
    try {
      const said = await leaveOriginal(conn.client, artifact.id, artifact.title);
      sources.library.removed(source, artifact.id);
      toast(said);
      props.onClose();
      props.onLeft?.();
      // Read again it is found closed, and what this phone saved of it goes.
      void conn.sync.refreshThread(artifact.id).catch(() => undefined);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <ConfirmSheet
      visible={!!artifact}
      title={leaveWords.ask}
      message={artifact ? `“${artifact.title || "Untitled"}”\n\n${leaveWords.message(artifact)}` : ""}
      confirmLabel={leaveWords.action}
      cancelLabel={leaveWords.stay}
      danger
      busy={busy}
      error={error}
      onConfirm={() => void leave()}
      onCancel={props.onClose}
    />
  );
}
