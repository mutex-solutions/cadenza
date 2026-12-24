/** Compares release numbers, for a server that needs a newer app than this one. */

/** The numbers of "0.3.1", "v0.3.1" or "0.3.1-rc.1"; null for a development build or anything that isn't a release number. */
function numbers(version: string | null | undefined): number[] | null {
  const m = /^v?(\d+(?:\.\d+)*)(?:-(?!.*\bdev\b)[0-9A-Za-z.-]+)?$/.exec(version ?? "");
  return m?.[1] ? m[1].split(".").map(Number) : null;
}

/** Whether version comes before minimum, number by number (0.10 after 0.9); false when either isn't a release number. */
export function versionOlder(version: string | null | undefined, minimum: string | null | undefined): boolean {
  const v = numbers(version);
  const min = numbers(minimum);
  if (!v || !min) return false;
  for (let i = 0; i < Math.max(v.length, min.length); i++) {
    const d = (v[i] ?? 0) - (min[i] ?? 0);
    if (d !== 0) return d < 0;
  }
  return false;
}
