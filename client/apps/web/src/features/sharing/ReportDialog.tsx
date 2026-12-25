/** Reports a copy someone sent you to its server's admins, with an optional reason. */
import { useState } from "react";
import { reasonProblem, reportCopy, type CopyToReport } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ReasonField } from "./ReasonField.tsx";

export function ReportDialog({ copy, title, onClose }: { copy: CopyToReport; title: string; onClose: () => void }) {
  const { client, toaster } = useServices();
  const [why, setWhy] = useState("");
  const send = async () => {
    await reportCopy(client, copy, why);
    toaster.show(S.sharing.reported);
  };
  return (
    <Confirm
      title={S.sharing.reportTitle(title)}
      confirmLabel={S.sharing.report}
      disabled={!!reasonProblem(why)}
      onClose={onClose}
      onConfirm={send}
    >
      <p>{S.sharing.reportHow}</p>
      <ReasonField value={why} onChange={setWhy} />
    </Confirm>
  );
}
