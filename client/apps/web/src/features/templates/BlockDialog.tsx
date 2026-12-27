// Hold the version and insertion point chosen at opening, even if a newer post arrives.
import { S } from "@cadenza/strings";
import { useEffect, useRef, useState } from "react";
import { Dialog } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useAskLeaving } from "../../app/useAskLeaving.tsx";
import { Catalog } from "./Catalog.tsx";
import { errorLine } from "@cadenza/app-transport";
import { HOME } from "../../app/unsentWords.ts";
import { claimForm } from "./keptForm.ts";
import { BlockForm, type Choice, type Chosen } from "./BlockForm.tsx";
import { addition, correction, titleOf } from "./choose.ts";
import { editable, partsOf, type Target } from "./refill.ts";
import "./templates.css";
const words = S.templates;

export default function BlockDialog({ target, close }: { target: Target; close: () => void }) {
  const note = "insert" in target;
  const { client, source } = useServices();
  const here = useRef(false);
  useEffect(() => {
    here.current = true;
    return () => void (here.current = false);
  }, []);
  const [at, place] = useState<number | undefined>(note ? 0 : undefined);
  const [chosen, set] = useState<Chosen>();
  const [error, fail] = useState("");
  const [held, count] = useState(0);
  const busy = held > 0;
  const hold = (delta: number) => count((n) => n + delta);
  async function pick(form: Promise<Choice>) {
    if (busy) return;
    hold(1);
    fail("");
    try {
      const choice = await form;
      const { changing, block } = choice;
      const place = `${target.id ?? "new"}/${changing ? `part/${changing.name}` : `add/${block}`}`;
      const kept = await claimForm(source?.id ?? HOME, place);
      if (here.current) set({ ...choice, kept });
      else kept.leave();
    } catch (e) {
      fail(errorLine(e));
    } finally {
      hold(-1);
    }
  }
  const { ask, question } = useAskLeaving({
    loses: () => chosen?.kept.loses() ?? false,
    again: () => undefined,
    why: S.leaving.form,
    text: () => chosen?.kept.text(chosen.fields) ?? "",
  });
  /** What was filled in and could not be kept is asked about first. */
  const unless = (go: () => void) => {
    if (busy) return;
    const may = ask();
    if (!may) return go();
    void may.then((yes) => yes && go());
  };
  const back = () => {
    fail("");
    if (chosen) set(undefined);
    else place(undefined);
  };
  return (
    <>
      {question}
      <Dialog
        title={chosen ? chosen.title : at === undefined ? "Edit" : words.add}
        onClose={() => unless(close)}
        onBack={chosen || (!note && at !== undefined) ? () => unless(back) : undefined}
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
    </>
  );
}
