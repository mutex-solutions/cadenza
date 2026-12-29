// A drawing nobody has looked at has no picture of its own until this browser draws one and stores it. What leaves the
// server in the meantime would go without it, so sending and exporting wait for the pictures that are on their way.
const underWay = new Set<Promise<unknown>>();

/** How long sending waits: a drawing goes without its picture rather than not at all. */
const PATIENCE = 10_000;

/** Work that ends once a drawing's picture is stored, or can't be. */
export function storesPicture(work: Promise<unknown>): void {
  const done = work.then(
    () => undefined,
    () => undefined,
  );
  underWay.add(done);
  void done.then(() => underWay.delete(done));
}

/** Settles when no picture is on its way any more, or after a while; it never fails. */
export async function picturesStored(): Promise<void> {
  if (!underWay.size) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([Promise.all(underWay), new Promise((late) => (timer = setTimeout(late, PATIENCE)))]);
  clearTimeout(timer);
}
