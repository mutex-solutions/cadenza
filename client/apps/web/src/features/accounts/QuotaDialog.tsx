import { PlainError } from "@cadenza/app-transport";
import { useState } from "react";
import { accountName, accountQuota, type AdminUser } from "@cadenza/app-state/web";
import { Confirm, TextField } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** Zero for both limits removes the override; a single zero leaves that resource unlimited. */
export function QuotaDialog({ user, onClose, onChanged }: { user: AdminUser; onClose: () => void; onChanged: (message: string) => void }) {
  const { client } = useServices();
  const name = accountName(user);
  const [artifacts, setArtifacts] = useState(String(user.usage.max_artifacts ?? 0));
  const [mb, setMB] = useState(String((user.usage.max_bytes ?? 0) / (1024 * 1024)));
  const save = async () => {
    const body = accountQuota(artifacts, mb);
    if (!body) throw new PlainError("Enter a whole number of artifacts and a storage limit of 0 MB or more.");
    await client.call("account-quota", { params: { id: user.id }, body });
    onChanged(`Updated limits for ${name}`);
  };
  return (
    <Confirm title={`Limits for ${name}`} confirmLabel="Save limits" onConfirm={save} onClose={onClose}>
      <div className="stack">
        <TextField type="number" label="Artifact limit" min={0} step={1} value={artifacts} onChange={(e) => setArtifacts(e.target.value)} />
        <TextField type="number" label="Storage limit (MB)" min={0} step="any" value={mb} onChange={(e) => setMB(e.target.value)} />
        <p>0 in both fields uses the server's defaults. 0 in only one means no limit for that one.</p>
      </div>
    </Confirm>
  );
}
