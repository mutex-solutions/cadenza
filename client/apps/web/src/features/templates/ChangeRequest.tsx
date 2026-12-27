// A sentence to copy to the agent of the reader’s choice.
import { useRef, useState } from "react";
import { S } from "@cadenza/strings";
import { useCopy } from "../../app/useCopy.ts";
import { Fold } from "./Fold.tsx";
export function ChangeRequest({ kind, name }: { kind: string; name: string }) {
  const words = S.templates;
  const [change, edit] = useState("");
  const ref = useRef<HTMLParagraphElement>(null);
  const request = `Change the ${kind} ${name}: ${change.trim() || "…"}`;
  const { copy, copied } = useCopy(request, ref);
  return (
    <Fold title={words.change}>
      <label htmlFor="request">{words.changes}</label>
      <textarea className="in" id="request" value={change} onChange={(e) => edit(e.target.value)} />
      <p ref={ref}>{request}</p>
      <button className="btn" disabled={!change.trim()} onClick={() => void copy()}>
        {copied ? words.copied : words.copy}
      </button>
      <p className="note">{words.wait}</p>
    </Fold>
  );
}
