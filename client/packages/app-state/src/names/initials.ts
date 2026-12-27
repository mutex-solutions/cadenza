/** First and last words for a badge. For an email use the part before @. */
export function initials(name: string): string {
  const at = name.indexOf("@");
  const parts = (at > 0 ? name.slice(0, at) : name)
    .normalize()
    .split(/[\s@._-]+/)
    .filter(Boolean);
  const first = Array.from(parts[0] ?? "?")[0] ?? "?";
  const last = parts.length > 1 ? (Array.from(parts.at(-1) ?? "")[0] ?? "") : "";
  return `${first}${last}`.toUpperCase();
}
