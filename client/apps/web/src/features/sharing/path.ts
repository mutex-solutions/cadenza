/** Where Shared with you is. */
export const SHARED_PATH = "/shared";

/** Shared with you, asking whether to report a copy. A copy's own page (/s/) links here too, with the version it shows, and to ?remove=. */
export function reportPath(id: string): string {
  return `${SHARED_PATH}?report=${encodeURIComponent(id)}`;
}
