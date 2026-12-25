/** Reports a copy someone sent you to its server's admins, with an optional reason. */
import { useState } from "react";
import { MAX_REPORT_REASON, reportCopy, type CopyToReport } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function ReportDialog({ copy, title, onClose }: { copy: CopyToReport; title: string; onClose: () => void }) {
  const { client, toaster } = useServices();
  const [why, setWhy] = useState("");
  const send = async () => {
    await reportCopy(client, copy, why);
    toaster.show(S.sharing.reported);
  };
  return (
    <Confirm title={S.sharing.reportTitle(title)} confirmLabel={S.sharing.report} onClose={onClose} onConfirm={send}>
      <p>{S.sharing.reportHow}</p>
      <label className="share-reason">
        {S.sharing.reportWhy}
        <textarea value={why} maxLength={MAX_REPORT_REASON} rows={3} onChange={(e) => setWhy(e.target.value)} />
      </label>
    </Confirm>
  );
}
