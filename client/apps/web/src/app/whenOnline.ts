/** A train or a laptop that wakes up can say "online" several times in a moment. */
const ROUND_MS = 2_000;

/** Calls `ask` at once when the browser is online again. If it says so again soon, `ask` follows once more, when the time is up. */
export function whenOnline(ask: () => void): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let again = false;
  const round = () => {
    again = false;
    timer = setTimeout(() => {
      timer = undefined;
      if (again) round();
    }, ROUND_MS);
    ask();
  };
  const online = () => {
    if (timer) again = true;
    else round();
  };
  window.addEventListener("online", online);
  return () => {
    clearTimeout(timer);
    window.removeEventListener("online", online);
  };
}
