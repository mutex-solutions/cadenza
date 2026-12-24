import { useEffect, useState } from "react";
import { ApiError, type Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** The server cuts a longer reason; it counts bytes, so it may still refuse one this long. */
const MAX_REASON = 900;

/** Reports a copy someone sent you to its server's admins, with an optional reason. It stays open while it sends. */
export function ReportSheet(props: { client?: Client; copy: { id: string; title: string } | null; onClose: () => void }) {
  const { toast } = useShell();
  const { client, copy } = props;
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const id = copy?.id;
  useEffect(() => {
    setWhy("");
    setError("");
  }, [id]);

  async function send() {
    if (!client || !id) return;
    setBusy(true);
    setError("");
    try {
      await client.call("shared-report", { params: { id }, body: { reason: why.trim() } });
      toast(S.sharing.reported);
      props.onClose();
    } catch (e) {
      // A server from before reports has no such route; a copy taken back is a 404 with another text.
      const old = e instanceof ApiError && e.message.toLowerCase().startsWith("no such api call");
      setError(old ? S.sharing.reportOld : errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet
      visible={!!copy}
      title={`Report “${copy?.title || "Untitled"}”?`}
      onClose={() => {
        if (!busy) props.onClose();
      }}
      testID="report-sheet"
    >
      <Note>{S.sharing.reportHow}</Note>
      <Field label={S.sharing.reportWhy} value={why} onChangeText={setWhy} maxLength={MAX_REASON} multiline testID="report-why" />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title={S.sharing.report} kind="primary" busy={busy} disabled={!client} onPress={() => void send()} testID="report-send" />
    </Sheet>
  );
}
