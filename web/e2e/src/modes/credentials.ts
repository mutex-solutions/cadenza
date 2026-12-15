// The credentials file a mode script writes (<state>/credentials.env):
// KEY=value lines, readable only by you. The seeder and the mode specs read
// secrets from it so they never pass through a command line or a log.
import { readFileSync } from "node:fs";

/** Parses KEY=value lines; blank lines and # comments are skipped. */
function parseCredentials(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const t = line.trim();
    if (!t || t.startsWith("#")) continue;
    const eq = t.indexOf("=");
    if (eq > 0) out[t.slice(0, eq)] = t.slice(eq + 1);
  }
  return out;
}

/** Reads and parses a credentials file. */
export function readCredentials(path: string): Record<string, string> {
  return parseCredentials(readFileSync(path, "utf8"));
}
