import { useState, type ChangeEvent } from "react";
import { importExport, importSummary } from "@cadenza/app-state";
import type { ImportOutput } from "@cadenza/app-transport/api";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/**
 * Settings → Data: export everything in one file, or bring an export in (R75).
 * An import sets this account's access level and retention settings to the
 * export's (the defaults when the export has none), so it asks first. Afterwards the library and the settings on
 * screen reload (onImported).
 */
export function DataSection({ upload, onImported }: { upload?: (file: File) => Promise<ImportOutput>; onImported?: () => void }) {
  const { client, library } = useServices();
  const [result, setResult] = useState("");
  const [picked, setPicked] = useState<File | null>(null);
  const send = upload ?? ((file: File) => importExport(client, file));
  const importFile = async (file: File) => {
    setResult("");
    setResult(importSummary(await send(file)));
    library.changed();
    onImported?.();
  };
  const pick = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (file) setPicked(file);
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
            Import an export
            <input type="file" accept=".zip,application/zip" onChange={pick} hidden />
          </label>
          <p className="small muted">
            Brings in an export from this or another Cadenza server, best into an empty account. Machines and devices pair again.
          </p>
        </div>
        {result && (
          <p className="small" role="status">
            {result}
          </p>
        )}
      </div>
      {picked && (
        <Confirm
          title={`Import ${picked.name}?`}
          confirmLabel="Import"
          danger
          onConfirm={() => importFile(picked)}
          onClose={() => setPicked(null)}
        >
          <p>
            This sets this account's agent access levels and retention settings to the export's, or to the defaults if the export has none.
          </p>
          <p>To keep this account's settings, import into a new, empty account instead. Artifacts and files are added.</p>
        </Confirm>
      )}
    </section>
  );
}
