// A source's heading over its rows. Each source folds on its own and stays folded after a reload.
import type { ReactNode } from "react";
import { S } from "@cadenza/strings";
import { Button } from "@cadenza/ui-web";
import { sourceNames } from "./sourceNames.ts";
import { useSources } from "./useSources.ts";
import { useServices } from "../../app/services.tsx";
import { useFolded } from "../library/useFolded.ts";
import { bandLine, type SourceLine } from "./wording.ts";
import "./registry.ts";

interface SourceBandProps {
  id: string;
  name: string;
  line: SourceLine;
  onRetry: () => void;
  /** Its rows; of a folded source only those that always show. */
  children: (shut: boolean) => ReactNode;
}

export function SourceBand({ id, name, line, onRetry, children }: SourceBandProps) {
  const { sources } = useServices();
  const { folded: isFolded, toggle } = useFolded();
  const label = sourceNames(useSources()).name(id === "home" ? "" : id) ?? name;
  const duplicate = label !== name;
  const key = `source:${id}`;
  const folded = isFolded(key);
  const out = line.status === "signed-out";
  return (
    <section className="src-sec" aria-label={label}>
      <div
        className={`src-band${duplicate ? " src-duplicate" : ""}${out ? " src-out" : ""}${line.status === "offline" ? " src-down" : ""}`}
        data-source={id}
      >
        <h2>
          {out ? (
            name
          ) : (
            <button type="button" aria-label={duplicate ? label : undefined} aria-expanded={!folded} onClick={() => toggle(key)}>
              {name}
            </button>
          )}
        </h2>
        <span className="src-line">{bandLine(line, Date.now())}</span>
        {line.status === "ok" && <span className="src-online">Online</span>}
        {line.status === "offline" && (
          <button type="button" className="linkbtn src-again" aria-label={`${S.library.retry}: ${label}`} onClick={onRetry}>
            {S.library.retry}
          </button>
        )}
        {out && !sources.full.noSignIn && (
          <Button
            small
            aria-label={duplicate ? `Sign in to ${label}` : undefined}
            className="src-in"
            onClick={() => void sources.full.signIn(id)}
          >
            Sign in
          </Button>
        )}
      </div>
      {out && sources.full.noSignIn && <p className="src-why">{sources.full.noSignIn}</p>}
      {!out && children(folded)}
    </section>
  );
}
