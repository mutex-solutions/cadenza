/** The optional reason of a report. One that is too long stays as typed, with a message; the dialog around it then doesn't send. */
import { useId } from "react";
import { reasonProblem } from "@cadenza/app-state";
import { S } from "@cadenza/strings";

export function ReasonField({ value, onChange }: { value: string; onChange: (why: string) => void }) {
  const id = useId();
  const problem = reasonProblem(value);
  return (
    <>
      <label className="share-reason">
        {S.sharing.reportWhy}
        <textarea
          value={value}
          rows={3}
          aria-invalid={!!problem}
          aria-describedby={problem ? id : undefined}
          onChange={(e) => onChange(e.target.value)}
        />
      </label>
      {problem && (
        <p id={id} className="error" role="status">
          {problem}
        </p>
      )}
    </>
  );
}
