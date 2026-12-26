/**
 * What a screen holds for each source, by its id, without that of sources nobody is signed in to: what one person was
 * shown is not left for the next. The same object while nothing has to go.
 */
export function ofSignedIn<T>(held: Record<string, T>, conns: Record<string, { signedIn: boolean }>): Record<string, T> {
  const kept = Object.entries(held).filter(([id]) => conns[id]?.signedIn);
  return kept.length === Object.keys(held).length ? held : Object.fromEntries(kept);
}
