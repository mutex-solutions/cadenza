/** Change: the end of a public page, Keep up to date and its name; for one still to be made also where it lives. */
import { useRef, useState, type ReactNode } from "react";
import {
  endLine,
  endsAfter,
  MAX_PAGE_NAME,
  OLD_HOST,
  PAGE_ENDS,
  setPage,
  unanswered,
  type PageChoices,
  type PageDays,
  type PublishPlace,
  type ShareRow,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, Segmented, Select, SwitchRow, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ConnectRow } from "./ConnectRow.tsx";
import { useHostCan } from "./useHostCan.ts";

const ENDS = PAGE_ENDS.map(({ days, label }) => ({ value: String(days), label }));

interface Fields {
  /** Undefined: the end stays as it is. */
  days?: PageDays;
  sync: boolean;
  name: string;
}

function ChangeDialog({
  start,
  endNow,
  canSet,
  error,
  syncHint,
  noSync,
  above,
  below,
  onDone,
  onClose,
}: {
  start: Fields;
  /** The end a page has already. */
  endNow?: string;
  /** Whether the page's server can end it; undefined until it is known. */
  canSet?: boolean;
  error?: ReactNode;
  syncHint: (on: boolean) => string;
  /** Only the newest version can be kept up to date. */
  noSync?: boolean;
  above?: ReactNode;
  below?: ReactNode;
  onDone: (f: Fields) => Promise<void>;
  onClose: () => void;
}) {
  const [f, setF] = useState(start);
  const done = useAction(async () => {
    await onDone(f);
    onClose();
  });
  return (
    <Dialog title="Change" onClose={onClose}>
      {above}
      {canSet === false ? (
        <p className="dlg-hint">
          {OLD_HOST}
          {f.days ? " So this page would not end." : ""}
        </p>
      ) : (
        <div className="fld">
          <span className="fld-l">Anybody can open it for</span>
          <Segmented
            label="Anybody can open it for"
            options={ENDS}
            value={f.days === undefined ? "" : String(f.days)}
            disabled={!canSet}
            onChange={(v) => setF({ ...f, days: Number(v) as PageDays })}
          />
          <p className="fld-h">
            {f.days === undefined ? `${endNow}. ` : f.days ? "Counted from now. " : ""}After its end nobody can open it.
          </p>
        </div>
      )}
      {error}
      <div className="cell-g">
        <SwitchRow
          label="Keep up to date"
          hint={noSync ? "Only the newest version can be kept up to date." : syncHint(f.sync)}
          on={f.sync}
          disabled={noSync}
          onToggle={() => setF({ ...f, sync: !f.sync })}
        />
      </div>
      <TextField
        label="Name, only you see it"
        value={f.name}
        maxLength={MAX_PAGE_NAME}
        autoComplete="off"
        onChange={(e) => setF({ ...f, name: e.target.value })}
      />
      {below}
      <ErrorText error={done.error} />
      <div className="dlg-actions">
        <Button variant="pri" busy={done.busy} onClick={() => void done.run()}>
          Done
        </Button>
      </div>
    </Dialog>
  );
}

/** Changes a page that is out: only what is different is sent. */
export function ChangePage({ page, onChanged, onClose }: { page: SentCopy; onChanged: () => void; onClose: () => void }) {
  const { client } = useServices();
  const { can, error, retry } = useHostCan(page.host_id);
  // Read once: the list may be read again while this is open.
  const [start] = useState(() => ({ days: page.ends_at ? undefined : (0 as const), sync: page.sync === "auto", name: page.name ?? "" }));
  // What the page has for certain: a field whose answer got lost is sent again with the next Done.
  const has = useRef<Partial<Fields>>(start);
  return (
    <ChangeDialog
      start={start}
      endNow={endLine(page.ends_at)}
      canSet={can?.setPages}
      error={<ErrorText error={error} onRetry={retry} />}
      syncHint={(on) =>
        on && !start.sync && page.behind > 0
          ? `Updates the page to version ${page.version + page.behind} now, then with every new version.`
          : "New versions go to the page on their own."
      }
      onDone={async ({ days, sync, name }) => {
        const was = has.current;
        const newEnd = days !== undefined && days !== was.days;
        const newName = name.trim() !== was.name;
        const lost = (e: unknown, sent: Partial<Fields>) => {
          if (unanswered(e)) has.current = { ...has.current, ...sent };
          throw e;
        };
        try {
          if (newEnd || newName) {
            await setPage(client, page.id, {
              ...(newEnd ? { ends_at: endsAfter(days) } : {}),
              ...(newName ? { name: name.trim() } : {}),
            }).catch((e: unknown) => lost(e, { ...(newEnd ? { days: undefined } : {}), ...(newName ? { name: undefined } : {}) }));
            has.current = { ...has.current, ...(newEnd ? { days } : {}), name: name.trim() };
          }
          if (sync !== was.sync) {
            await client.call("copy-sync", { params: { id: page.id }, body: { sync } }).catch((e: unknown) => lost(e, { sync: undefined }));
            has.current = { ...has.current, sync };
          }
        } finally {
          onChanged();
        }
      }}
      onClose={onClose}
    />
  );
}

/** The choices of the page to come. */
export function ChangeNewPage({
  choices,
  places,
  connect,
  older,
  onConnected,
  onDone,
  onClose,
}: {
  choices: PageChoices;
  places: PublishPlace[];
  connect: (ShareRow & { kind: "connect" })[];
  older: boolean;
  onConnected: () => void;
  onDone: (c: PageChoices) => void;
  onClose: () => void;
}) {
  const [hostId, setHostId] = useState(choices.hostId);
  const { can, error, retry } = useHostCan(hostId);
  return (
    <ChangeDialog
      start={choices}
      canSet={can?.setPages}
      error={<ErrorText error={error} onRetry={retry} />}
      noSync={older}
      syncHint={() => "New versions go to the page on their own."}
      above={
        places.length > 1 && (
          <Select
            label="Where it lives"
            value={hostId}
            onChange={setHostId}
            options={places.map((p) => ({ value: p.hostId, label: p.name === p.address ? p.name : `${p.name} (${p.address})` }))}
          />
        )
      }
      below={
        <ul className="share-list">
          {connect.map((r) => (
            <ConnectRow key={r.hosted ? "hosted" : "another"} row={r} onConnected={onConnected} />
          ))}
        </ul>
      }
      // An end only where it holds. While that isn't known it stays: a server that can't end pages refuses to make one with an end.
      onDone={async (f) => onDone({ hostId, name: f.name.trim(), sync: f.sync, days: can?.setPages === false ? 0 : (f.days ?? 0) })}
      onClose={onClose}
    />
  );
}
