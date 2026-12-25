/**
 * For lists that are read again on every change: call it before each read, and after the answer ask the returned
 * function whether that read is still the newest. An older answer that comes last must not replace a newer one.
 * One per screen; key keeps apart lists that are read separately.
 */
export function newestOnly(): (key?: string) => () => boolean {
  const asked = new Map<string, number>();
  return (key = "") => {
    const mine = (asked.get(key) ?? 0) + 1;
    asked.set(key, mine);
    return () => asked.get(key) === mine;
  };
}
