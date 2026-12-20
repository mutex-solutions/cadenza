/**
 * The app icon's badge follows what needs you across every source, once at
 * least one source has said (round 1: the badge stayed at 1 after answering).
 * Null while nothing has loaded, so a cold start doesn't clear a real badge.
 */
export function badgeFor(libs: { counts?: { needs_you?: number } | null }[]): number | null {
  const known = libs.filter((l) => l.counts);
  if (known.length === 0) return null;
  return known.reduce((n, l) => n + (l.counts?.needs_you ?? 0), 0);
}
