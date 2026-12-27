/** A copy sent to a person: who has it, its state, and its controls. */
import { personCopy, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { CopyControls } from "./CopyControls.tsx";
import { DestHead } from "./DestHead.tsx";

export function PersonCopyCard({
  copy,
  here,
  hosts,
  onChanged,
}: {
  copy: SentCopy;
  here: ShareSource;
  hosts: ShareHost[];
  onChanged: () => void;
}) {
  const words = personCopy(copy, here, hosts);
  return (
    <li className="cz-dest">
      <DestHead icon={copy.audience === "link" ? "link" : "people"} title={words.title}>
        {words.status}
      </DestHead>
      <CopyControls copy={copy} words={words} onChanged={onChanged} />
    </li>
  );
}
