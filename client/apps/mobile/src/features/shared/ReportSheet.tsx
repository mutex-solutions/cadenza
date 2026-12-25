import { useEffect, useState } from "react";
import { reasonProblem, reportCopy, type CopyToReport } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** Reports a copy someone sent you to its server's admins, with an optional reason. It stays open while it sends. */
export function ReportSheet(props: { client?: Client; copy: (CopyToReport & { title: string }) | null; onClose: () => void }) {
  const { toast } = useShell();
  const { client, copy } = props;
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const id = copy?.id;
  const tooLong = reasonProblem(why);
  useEffect(() => {
    setWhy("");
    setError("");
  }, [id]);

  async function send() {
    if (!client || !copy) return;
    setBusy(true);
    setError("");
    try {
      await reportCopy(client, copy, why);
      toast(S.sharing.reported);
      props.onClose();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet
      visible={!!copy}
      title={S.sharing.reportTitle(copy?.title ?? "")}
      onClose={() => {
        if (!busy) props.onClose();
      }}
      testID="report-sheet"
    >
      <Note>{S.sharing.reportHow}</Note>
      <Field label={S.sharing.reportWhy} value={why} onChangeText={setWhy} error={tooLong} multiline testID="report-why" />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button
        title={S.sharing.report}
        kind="primary"
        busy={busy}
        disabled={!client || !!tooLong}
        onPress={() => void send()}
        testID="report-send"
      />
    </Sheet>
  );
}
