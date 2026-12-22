/**
 * The app icon's badge: what needs you across every source. Each source's pushes set the badge too, but a source
 * knows only its own count, so the phone tells each one what its other sources had.
 */
type Counted = { source: { id: string }; counts?: { needs_you?: number } | null };

/** Null until a source has answered, so a cold start doesn't clear a real badge. */
export function badgeFor(libs: { counts?: { needs_you?: number } | null }[]): number | null {
  const known = libs.filter((l) => l.counts);
  if (known.length === 0) return null;
  return known.reduce((n, l) => n + (l.counts?.needs_you ?? 0), 0);
}

/** For each source that has answered: what needs you on the others, which its pushes add to its own count. */
export function badgeShares(libs: Counted[]): Map<string, number> {
  const total = badgeFor(libs) ?? 0;
  const out = new Map<string, number>();
  for (const l of libs) if (l.counts) out.set(l.source.id, total - (l.counts.needs_you ?? 0));
  return out;
}

/** What sharing the badge needs; sent remembers what each source last accepted, so nothing is sent twice. */
export interface BadgeShareDeps {
  deviceOf: (sourceId: string) => Promise<string | null>;
  send: (sourceId: string, deviceId: string, others: number) => Promise<void>;
  sent: Map<string, string>;
}

/** Tells each source that sends this phone notifications what its other sources have; a failure retries next time. */
export async function shareBadges(shares: Map<string, number>, d: BadgeShareDeps): Promise<void> {
  await Promise.all(
    [...shares].map(async ([sourceId, others]) => {
      const deviceId = await d.deviceOf(sourceId);
      if (!deviceId) return;
      const key = `${deviceId}:${others}`;
      if (d.sent.get(sourceId) === key) return;
      await d.send(sourceId, deviceId, others).then(
        () => void d.sent.set(sourceId, key),
        () => undefined,
      );
    }),
  );
}
