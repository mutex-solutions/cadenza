import { waitingWords, type Waits } from "@cadenza/app-state";

/** What waits inside: "12 artifacts · 3 unread · 2 need you". */
export function WaitLine({ waits, total = true }: { waits: Waits; total?: boolean }) {
  const { text, need } = waitingWords(waits, total);
  if (!text && !need) return null;
  return (
    <span className="note waits">
      {text}
      {text && need && " · "}
      {need && <b>{need}</b>}
    </span>
  );
}
