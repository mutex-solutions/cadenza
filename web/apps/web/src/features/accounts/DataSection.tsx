import { useState, type ChangeEvent } from "react";
import { importExport, importSummary } from "@cadenza/app-state";
import type { ImportOutput } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/** Settings → Data: export everything in one file, or bring an export in (R75). */
export function DataSection({ upload }: { upload?: (file: File) => Promise<ImportOutput> }) {
  const { client } = useServices();
  const [result, setResult] = useState("");
  const send = upload ?? ((file: File) => importExport(file, { baseUrl: client.baseUrl }));
  const add = useAction(async (file: File) => {
    setResult("");
    setResult(importSummary(await send(file)));
  });
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (file) void add.run(file);
  };
  return (
    <section className="panel" aria-labelledby="data-title">
      <h2 id="data-title">Data</h2>
      <div className="stack">
        <div>
          <a className="btn" href={`${client.baseUrl}/v1/account/export`} download>
            Export everything
          </a>
          <p className="small muted">Artifacts, files, versions, permissions, contacts and settings in one file.</p>
        </div>
        <div>
          <label className="btn">
            {add.busy ? "Importing…" : "Import an export"}
            <input type="file" accept=".zip,application/zip" onChange={picked} disabled={add.busy} hidden />
          </label>
          <p className="small muted">Adds an export from this or another Cadenza server. Machines and devices pair again.</p>
        </div>
        {result && (
          <p className="small" role="status">
            {result}
          </p>
        )}
        <ErrorText error={add.error} />
      </div>
    </section>
  );
}
