// Opening a canvas in an editor, on the web and the phone. Without a connection it is tried again until the draft is
// here, so an editor opened offline fills by itself.
import { ApiError } from "@cadenza/app-transport";
import { retryDelay } from "../retry.ts";
import type { DraftHold } from "./drafts.ts";

/** No connection, or a proxy answering for a server that is starting. */
const isAway = (e: unknown) => e instanceof ApiError && (e.offline || [502, 503, 504].includes(e.status));

type Opened = Awaited<ReturnType<DraftHold["open"]>>;

/** Opens the draft; onError hears each failure. Returns how to stop, after which neither is called. */
export function openDraft(
  hold: Pick<DraftHold, "open">,
  draftId: string | undefined,
  onOpen: (got: Opened) => void,
  onError: (e: unknown) => void,
): () => void {
  let live = true;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const attempt = (n: number) => {
    hold.open(draftId).then(
      (got) => {
        if (live) onOpen(got);
      },
      (e: unknown) => {
        if (!live) return;
        onError(e);
        if (isAway(e)) timer = setTimeout(() => attempt(n + 1), retryDelay(n));
      },
    );
  };
  attempt(0);
  return () => {
    live = false;
    clearTimeout(timer);
  };
}
