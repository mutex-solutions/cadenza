import { useState, type ChangeEvent, type ReactNode } from "react";
import { importExport, importSummary } from "@cadenza/app-state";
import type { ImportOutput } from "@cadenza/app-transport/api";
import { Confirm, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** An export chosen for import, bound to the account that chose it. */
interface Picked {
  file: File;
  account: string;
}

/**
 * Settings → Data: export everything in one file, or bring an export in (R75).
 * An import sets this account's access level and retention settings to the
 * export's (the defaults when the export has none), so it asks first. Afterwards the library and the settings on
 * screen reload (onImported).
 *
 * account is the signed-in account (owner_id). The import is bound to the
 * account that chose the file: it is refused here if this screen's account
 * changed, and the server refuses it if the session now belongs to another
 * account (signed in as someone else in another tab), so one account's export
 * never replaces another's settings.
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
  const [result, setResult] = useState("");
  const [picked, setPicked] = useState<Picked | null>(null);
  const send = upload ?? ((file: File, to: string) => importExport(client, file, to));
  const importFile = async (p: Picked) => {
    if (p.account !== account) {
      throw new Error("You're signed in to another account now. Choose the file again to import into this one.");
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
            href={`${client.baseUrl}/api/v1/account/export`}
            download
            aria-label="Export everything"
            aria-describedby="data-export-h"
          >
            <span className="set-tx">
              <span className="set-ink">Export everything</span>
              <small id="data-export-h">Artifacts, files, versions, permissions, contacts and settings in one file.</small>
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
                Brings in an export from this or another Cadenza server, best into an empty account. Machines and devices pair again.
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
            This sets this account's agent access levels and retention settings to the export's, or to the defaults if the export has none.
          </p>
          <p>To keep this account's settings, import into a new, empty account instead. Artifacts and files are added.</p>
        </Confirm>
      )}
    </section>
  );
}
