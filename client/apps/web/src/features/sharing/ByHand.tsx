/** An address the browser would not copy: shown and selected, with the keys to press. */
import { useEffect, useRef } from "react";
import { copyKeysHint, selectText } from "../../app/clipboard.ts";

export function ByHand({ link }: { link: string }) {
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (field.current) selectText(field.current);
  }, [link]);
  return (
    <span className="share-hand">
      <input ref={field} className="field mono" readOnly value={link} aria-label="Address" />
      <small role="status">The link is selected. {copyKeysHint()}</small>
    </span>
  );
}
