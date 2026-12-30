import { useCallback, useEffect, useState } from "react";
import { AGENTS_ARCHIVE } from "@cadenza/app-state";
import { ErrorText, Segmented, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import type { Say } from "./Notice.tsx";

const CHOICES: [number, string][] = [
  [0, "Forever"],
  [90, "90 days"],
  [30, "30 days"],
];

/** Settings → Data: how long archived artifacts are kept, and whose work agents may archive. */
export function DataSection({ say }: { say: Say }) {
  const { client } = useServices();
  const [days, setDays] = useState<number | null>(null);
  const [grace, setGrace] = useState(7);
  // Undefined on a server from before agents could archive: then there is nothing to set.
  const [others, setOthers] = useState<boolean>();
  const begin = useLatest();
  const load = useCallback(() => {
    const newest = begin();
    client.call("retention").then(
      (r) => {
        if (!newest()) return;
        setDays(r.archived_days);
        setGrace(r.grace_days);
        setOthers(r.agents_archive_others);
      },
      () => undefined,
    );
  }, [client, begin]);
  // Another browser can change these, so look again when this tab is back in front.
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);
  const set = useAction(async (d: number) => {
    // What is shown may be another browser's past: pressing it chooses it, unless the server has it already.
    if (d === days && (await client.call("retention")).archived_days === d) return;
    const r = await client.call("retention-set", { body: { archived_days: d } });
    begin(); // An older read must not undo this choice.
    setDays(r.archived_days);
    say(d === 0 ? "Archived artifacts are kept" : `Archived artifacts are deleted after ${d} days`);
  });
  const setAgents = useAction(async (on: boolean) => {
    const r = await client.call("retention-set", { body: { agents_archive_others: on } });
    begin();
    setOthers(r.agents_archive_others);
    say(on ? AGENTS_ARCHIVE.on : AGENTS_ARCHIVE.off);
  });
  return (
    <section className="set-section" aria-labelledby="set-data">
      <h2 id="set-data" className="set-lbl">
        Data
      </h2>
      <p className="set-note set-before">Keep archived items</p>
      <Segmented
        label="Keep archived items"
        options={CHOICES.map(([d, label]) => ({ value: String(d), label }))}
        value={days === null ? "" : String(days)}
        disabled={days === null}
        busy={set.busy}
        again
        onChange={(v) => void set.run(Number(v))}
      />
      <ErrorText error={set.error} />
      {others !== undefined && (
        <div className="set-cells set-after-note">
          <SwitchRow
            label={AGENTS_ARCHIVE.label}
            hint={AGENTS_ARCHIVE.hint}
            on={others}
            disabled={setAgents.busy}
            onToggle={() => void setAgents.run(!others)}
          />
        </div>
      )}
      <ErrorText error={setAgents.error} />
      <p className="set-note">
        A deleted artifact disappears right away. Its files are deleted for good after {grace} days. Public pages on other sources stay.
      </p>
    </section>
  );
}
