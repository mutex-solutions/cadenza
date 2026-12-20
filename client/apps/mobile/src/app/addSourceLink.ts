/**
 * The server address in a cadenza://add-source?url=… link, the one a server's
 * QR code holds (Settings → Connect a phone), or null for any other link. Only
 * http and https addresses count.
 */
export function addSourceUrl(link: string): string | null {
  const prefix = "cadenza://add-source?";
  if (!link.startsWith(prefix)) return null;
  const raw = new URLSearchParams(link.slice(prefix.length)).get("url");
  if (!raw) return null;
  try {
    const u = new URL(raw);
    if ((u.protocol !== "http:" && u.protocol !== "https:") || !u.host || u.username || u.password) return null;
    return `${u.protocol}//${u.host}`;
  } catch {
    return null;
  }
}
