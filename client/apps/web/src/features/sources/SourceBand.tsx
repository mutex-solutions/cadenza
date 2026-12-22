// Each source folds independently, even when two servers have identical machine ids.
import { useState, type ReactNode } from "react";
import { Button } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { bandLine, type SourceLine } from "./wording.ts";

export function SourceBand({ id, name, line, children }: { id: string; name: string; line: SourceLine; children: ReactNode }) {
  const { sources } = useServices();
  const [folded, setFolded] = useState(false);
  const out = line.status === "signed-out";
  return (
    <section className="src-sec" aria-label={name}>
      <div className={`src-band${out ? " src-out" : ""}${line.status === "offline" ? " src-down" : ""}`} data-source={id}>
        <h2>
          {out ? (
            name
          ) : (
            <button type="button" aria-expanded={!folded} onClick={() => setFolded(!folded)}>
              {name}
            </button>
          )}
        </h2>
        <span className="src-line">{bandLine(line, Date.now())}</span>
        {line.status === "ok" && <span className="src-online">Online</span>}
        {out && !sources.noSignIn && (
          <Button small className="src-in" onClick={() => void sources.signIn(id)}>
            Sign in
          </Button>
        )}
      </div>
      {out && sources.noSignIn && <p className="src-why">{sources.noSignIn}</p>}
      {!out && !folded && children}
    </section>
  );
}
