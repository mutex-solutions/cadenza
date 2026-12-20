/**
 * The app icon's badge: what needs you across every source. Null until a source has answered, so a cold start
 * doesn't clear a real badge.
 */
export function badgeFor(libs: { counts?: { needs_you?: number } | null }[]): number | null {
  const known = libs.filter((l) => l.counts);
  if (known.length === 0) return null;
  return known.reduce((n, l) => n + (l.counts?.needs_you ?? 0), 0);
}
