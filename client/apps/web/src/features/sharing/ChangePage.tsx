/** Change: the end of a public page, Keep up to date and its name; for one still to be made also where it lives. */
import { useRef, useState, type ReactNode } from "react";
import {
  endLine,
  endsIn,
  OLD_HOST,
  PAGE_ENDS,
  setPage,
  unanswered,
  type PageChoices,
  type PageDays,
  type PublishPlace,
  syncHint,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, Segmented, Select, SwitchRow, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { HostRetry } from "./HostRetry.tsx";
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
  onDone: (f: Fields) => Promise<void>;
  onClose: () => void;
}) {
  const [f, setF] = useState(start);
  const done = useAction(async () => {
    await onDone(f);
    onClose();
  });
  const old = `${OLD_HOST}${f.days ? " So this page would not end." : ""}`;
  return (
    <Dialog className="share-dlg" title="Change" onClose={onClose}>
      {above}
      <div className="share-slot">
        <p className="dlg-hint" aria-hidden={canSet !== false} data-line={canSet === false ? undefined : old}>
          {canSet === false && old}
        </p>
        {error}
        <div className="fld" aria-hidden={canSet === false || !!error}>
          <span className="fld-l">Expires</span>
          <Segmented
            label="Expires"
            options={ENDS}
            value={f.days === undefined ? "" : String(f.days)}
            disabled={!canSet}
            onChange={(v) => setF({ ...f, days: Number(v) as PageDays })}
          />
          <p className="fld-h">
            {f.days === undefined
              ? `${endNow}. After that, no one can open it.`
              : f.days
                ? "Counted from now."
                : "Open until you turn it off."}
          </p>
        </div>
      </div>
      <div className="cell-g">
        <SwitchRow
          label="Keep up to date"
          hint={noSync ? "Only the newest version can be kept up to date." : syncHint(f.sync)}
          on={f.sync}
          disabled={noSync}
          onToggle={() => setF({ ...f, sync: !f.sync })}
        />
      </div>
      <TextField label="Name, only you see it" value={f.name} autoComplete="off" onChange={(e) => setF({ ...f, name: e.target.value })} />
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
      error={error ? <HostRetry error={error} retry={retry} /> : null}
      syncHint={(on) =>
        syncHint(
          page,
          on && !start.sync && page.behind > 0
            ? `Updates the page to version ${page.version + page.behind} now, then with every new version.`
            : "New versions go to the page on their own.",
        )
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
              ...(newEnd ? endsIn(days) : {}),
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

/** The servers a page can live on, each with its address. */
export const placeOptions = (places: readonly PublishPlace[]) =>
  places.map((p) => ({ value: p.hostId, label: p.name === p.address ? p.name : `${p.name} (${p.address})` }));

/** The choices of the page to come. */
export function ChangeNewPage({
  choices,
  places,
  older,
  onDone,
  onClose,
}: {
  choices: PageChoices;
  places: PublishPlace[];
  older: boolean;
  onDone: (c: PageChoices) => void;
  onClose: () => void;
}) {
  const [hostId, setHostId] = useState(choices.hostId);
  const { can, error, retry } = useHostCan(hostId);
  return (
    <ChangeDialog
      start={choices}
      canSet={can?.setPages}
      error={error ? <HostRetry error={error} retry={retry} /> : null}
      noSync={older}
      syncHint={() => "New versions go to the page on their own."}
      above={places.length > 1 && <Select label="Where it lives" value={hostId} onChange={setHostId} options={placeOptions(places)} />}
      // An end only where it holds. While that isn't known it stays: a server that can't end pages refuses to make one with an end.
      onDone={async (f) => onDone({ hostId, name: f.name.trim(), sync: f.sync, days: can?.setPages === false ? 0 : (f.days ?? 0) })}
      onClose={onClose}
    />
  );
}
