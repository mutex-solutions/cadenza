import { PlainError } from "@cadenza/app-transport";
import { useState, type ChangeEvent, type ReactNode } from "react";
import { importExport, importSummary } from "@cadenza/app-state/web";
import type { ImportOutput } from "@cadenza/app-transport/api";
import { Confirm, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useExportDownload } from "./useExportDownload.ts";

/** An export chosen for import, bound to the account that chose it. */
interface Picked {
  file: File;
  account: string;
}

/**
 * Settings → Data: export everything in one file, or bring an export in (it replaces the access level and retention).
 * The import is bound to the account that chose the file, here and on the server, so a switch of account in another
 * tab never lets one account's export replace another's settings.
 */
export function DataSection({
  account,
  upload,
  onImported,
  danger,
}: {
  account: string;
  /** The last cell, Delete account, when this account may delete itself. */
  danger?: ReactNode;
  upload?: (file: File, account: string) => Promise<ImportOutput>;
  onImported?: () => void;
}) {
  const { client, library } = useServices();
  const download = useExportDownload();
  const [result, setResult] = useState("");
  const [picked, setPicked] = useState<Picked | null>(null);
  const send = upload ?? ((file: File, to: string) => importExport(client, file, to));
  const importFile = async (p: Picked) => {
    if (p.account !== account) {
      throw new PlainError("You're signed in to another account now. Choose the file again to import into this one.");
    }
    setResult("");
    setResult(importSummary(await send(p.file, p.account)));
    library.changed();
    onImported?.();
  };
  const pick = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (file) setPicked({ file, account });
  };
  return (
    <section className="set-section" aria-label="Export and import">
      <ul className="set-cells set-after-note">
        <li>
          <a
            className="set-cell"
            href={download.href}
            onClick={download.onClick}
            download
            aria-label="Export everything"
            aria-describedby="data-export-h"
          >
            <span className="set-tx">
              <span className="set-ink">Export everything</span>
              <small id="data-export-h">Artifacts, files, versions, access you gave and settings in one file.</small>
            </span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </a>
        </li>
        <li>
          <label className="set-cell set-file">
            <span className="set-tx">
              <span className="set-ink">Import an export</span>
              <small id="data-import-h">
                Brings in an export from this or another Cadenza server, best into an empty account. CLIs, phones and browsers connect
                again.
              </small>
            </span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
            <input
              type="file"
              accept=".zip,application/zip"
              aria-label="Import an export"
              aria-describedby="data-import-h"
              onChange={pick}
              disabled={picked !== null}
              className="sr-only"
            />
          </label>
        </li>
        {danger && <li>{danger}</li>}
      </ul>
      {download.note && (
        <p className="set-note" role="status">
          {download.note}
        </p>
      )}
      {result && (
        <p className="set-note" role="status">
          {result}
        </p>
      )}
      {picked && (
        <Confirm
          title={`Import ${picked.file.name}?`}
          confirmLabel="Import"
          danger
          onConfirm={() => importFile(picked)}
          onClose={() => setPicked(null)}
        >
          <p>
            Importing replaces this account's access level, what agents can edit and the archive settings with the export's, or with the
            defaults if it has none.
          </p>
          <p>To keep this account's settings, import into a new, empty account instead. Artifacts and files are added.</p>
        </Confirm>
      )}
    </section>
  );
}
