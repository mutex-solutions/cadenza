import { useEffect, useState } from "react";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";

const CHOICES: [number, string][] = [
  [0, "Keep archived forever"],
  [90, "90 days"],
  [30, "30 days"],
];

/** Settings → Data (ADR-0017): how long archived artifacts are kept. */
export function DataSection({ say }: { say: Say }) {
  const { client } = useServices();
  const [days, setDays] = useState<number | null>(null);
  const [grace, setGrace] = useState(7);
  useEffect(() => {
    client.call("retention").then(
      (r) => {
        setDays(r.archived_days);
        setGrace(r.grace_days);
      },
      () => undefined,
    );
  }, [client]);
  const set = useAction(async (d: number) => {
    const r = await client.call("retention-set", { body: { archived_days: d } });
    setDays(r.archived_days);
    say(d === 0 ? "Archived artifacts are kept" : `Archived artifacts are deleted after ${d} days`);
  });
  return (
    <section className="set-section" aria-labelledby="set-data">
      <h2 id="set-data" className="set-lbl">
        Data
      </h2>
      <div className="set-seg" role="radiogroup" aria-label="Keep archived artifacts">
        {CHOICES.map(([d, label]) => (
          <button
            key={d}
            type="button"
            role="radio"
            aria-checked={days === d}
            disabled={days === null || set.busy}
            onClick={() => void set.run(d)}
          >
            {label}
          </button>
        ))}
      </div>
      <ErrorText error={set.error} />
      <p className="set-note">
        A deleted artifact is gone at once; its files are removed for good after {grace} days. Copies on share hosts stay.
      </p>
    </section>
  );
}
