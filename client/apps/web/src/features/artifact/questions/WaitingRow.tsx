import type { ReactNode } from "react";
import { questionWords } from "@cadenza/app-state";

/** One thing that waits to be sent, with Change and Take out. about names it for a screen reader. */
export function WaitingRow({
  about,
  children,
  onChange,
  onTakeOut,
}: {
  about: string;
  children: ReactNode;
  onChange: () => void;
  onTakeOut: () => void;
}) {
  return (
    <li className="cz-waiting-row">
      <span>{children}</span>
      <button type="button" className="cz-link" aria-label={`${questionWords.change}: ${about}`} onClick={onChange}>
        {questionWords.change}
      </button>
      <button type="button" className="cz-link" aria-label={`${questionWords.takeOut}: ${about}`} onClick={onTakeOut}>
        {questionWords.takeOut}
      </button>
    </li>
  );
}
