import { waitingWords, type Waits } from "@cadenza/app-state";

/** What waits inside: "12 artifacts · 3 unread · 2 need you", after `lead` when there is anything to say. */
export function WaitLine({ waits, total = true, lead = "" }: { waits: Waits; total?: boolean; lead?: string }) {
  const { text, need } = waitingWords(waits, total);
  if (!text && !need) return null;
  return (
    <span className="note waits">
      {lead}
      {text}
      {text && need && " · "}
      {need && <b>{need}</b>}
    </span>
  );
}
