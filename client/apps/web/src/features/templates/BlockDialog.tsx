// Hold the version and insertion point chosen at opening, even if a newer post arrives.
import { S } from "@cadenza/strings";
import { useState } from "react";
import { Dialog } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Catalog } from "./Catalog.tsx";
import { errorLine } from "@cadenza/app-transport";
import { BlockForm, type Chosen } from "./BlockForm.tsx";
import { addition, correction, titleOf } from "./choose.ts";
import { editable, partsOf, type Target } from "./refill.ts";
import "./templates.css";
const words = S.templates;

export default function BlockDialog({ target, close }: { target: Target; close: () => void }) {
  const note = "insert" in target;
  const { client } = useServices();
  const [at, place] = useState<number | undefined>(note ? 0 : undefined);
  const [chosen, set] = useState<Chosen>();
  const [error, fail] = useState("");
  const [held, count] = useState(0);
  const busy = held > 0;
  const hold = (delta: number) => count((n) => n + delta);
  async function pick(form: Promise<Chosen>) {
    if (busy) return;
    hold(1);
    fail("");
    try {
      set(await form);
    } catch (e) {
      fail(errorLine(e));
    } finally {
      hold(-1);
    }
  }
  const back = () => {
    if (busy) return;
    fail("");
    if (chosen) set(undefined);
    else place(undefined);
  };
  return (
    <Dialog
      title={chosen ? chosen.title : at === undefined ? "Edit" : words.add}
      onClose={() => {
        if (!busy) close();
      }}
      onBack={chosen || (!note && at !== undefined) ? back : undefined}
      className="tpl-dialog"
    >
      <div className="tpl">
        {error && <p role="alert">{error}</p>}
        {chosen ? (
          <BlockForm chosen={chosen} target={target} at={at ?? 0} busy={busy} hold={hold} close={close} />
        ) : at !== undefined || note ? (
          <Catalog pick browse customOnly={note} onPick={(entry) => void pick(addition(client, entry))} />
        ) : (
          <>
            <p className="note">{words.newVersion}</p>
            {[...partsOf(target.post), null].map((part, i) => (
              <div key={part?.name ?? "end"}>
                <button className="link here" aria-label={words.here} onClick={() => place(i)}>
                  ＋
                </button>
                {part && (
                  <div className="part">
                    {titleOf(part)}
                    {editable(target.post, part) && (
                      <button
                        type="button"
                        className="link"
                        aria-label={`Edit ${titleOf(part)}`}
                        disabled={busy}
                        onClick={() => void pick(correction(client, target.post, part))}
                      >
                        Edit
                      </button>
                    )}
                  </div>
                )}
              </div>
            ))}
          </>
        )}
      </div>
    </Dialog>
  );
}
