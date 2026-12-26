// How long a pull to refresh waits for a source.

/**
 * One request may take longer, and a pull makes several.
 * @internal Exported for its tests.
 */
export const PULL_WAIT_MS = 10_000;

/** What `ask` answers, or false once the wait is over: then `late` runs. */
export async function whilePulling(ask: Promise<boolean>, late: () => void): Promise<boolean> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const over = new Promise<false>((done) => {
    timer = setTimeout(() => {
      done(false);
      late();
    }, PULL_WAIT_MS);
  });
  try {
    return await Promise.race([ask, over]);
  } finally {
    clearTimeout(timer);
  }
}
