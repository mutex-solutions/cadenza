/**
 * Upload checks before sending: the secret file names the server refuses (internal/media/secretname.go, the same
 * rule and the same test names) and its size limits (internal/media). The server checks again.
 */

const SECRET_NAMES = new Set([
  ".env",
  ".envrc",
  "credentials.json",
  "credentials",
  "service-account.json",
  ".npmrc",
  ".netrc",
  "_netrc",
  ".pypirc",
  ".pgpass",
  ".git-credentials",
  ".htpasswd",
  "secrets.json",
  "kubeconfig",
]);
/** Refused as an extension anywhere after the first part of the name (server.pem.bak). */
const SECRET_EXTS = new Set(["pem", "key", "p12", "pfx", "jks", "keystore", "kdbx"]);
/** SSH private keys start with these (id_rsa.old, id_ed25519_work); their .pub halves are public. */
const SSH_KEYS = ["id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"];
const ENV_EXAMPLES = new Set([".env.example", ".env.sample", ".env.template"]);

const MB = 1 << 20;

/** A file's base name as the check compares it: no format characters, fullwidth forms folded, trimmed, lower case. */
function normalName(name: string): string {
  const folded = name
    .replace(/\p{Cf}/gu, "")
    .replace(/[\uff01-\uff5e]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xff01 + 0x21))
    .replace(/\u3000/g, " ");
  const base = folded.split(/[\\/]/).pop() ?? folded;
  return base
    .trim()
    .replace(/[. ]+$/, "")
    .toLowerCase();
}

/**
 * True when a file name says it holds secrets.
 * @internal Exported for its tests.
 */
export function looksSecret(name: string): boolean {
  const n = normalName(name);
  if (SECRET_NAMES.has(n)) return true;
  if (ENV_EXAMPLES.has(n)) return false;
  if (n.startsWith(".env.") || n.endsWith(".env")) return true;
  if (SSH_KEYS.some((k) => n.startsWith(k)) && !n.endsWith(".pub")) return true;
  return n
    .split(".")
    .slice(1)
    .some((part) => SECRET_EXTS.has(part));
}

/** The largest file the server stores for a content type. */
function maxUploadBytes(type: string): number {
  if (type === "video/mp4" || type.startsWith("video/")) return 500 * MB;
  if (type === "text/html") return 10 * MB;
  if (type.startsWith("image/")) return 100 * MB; // photos are resized to WebP before upload
  return 25 * MB;
}

/** A cancelled picker is quiet. A nonempty selection must include a Cadenza file. */
export function cadenzaFile<T extends { name: string }>(files: readonly T[]): T | undefined {
  const file = files.find((f) => /\.cadenza$/i.test(f.name));
  if (files.length && !file) throw new Error("Choose a .cadenza file.");
  return file;
}

/** Why a file can't be uploaded, in plain words, or null when it can. */
export function uploadProblem(file: { name: string; size: number; type: string }): string | null {
  if (looksSecret(file.name)) return `Looks like a secret (${file.name}). Not uploaded.`;
  const max = maxUploadBytes(file.type);
  if (file.size > max) return `Over ${max / MB} MB, the limit for this kind of file. Not uploaded.`;
  if (file.size === 0) return "The file is empty. Not uploaded.";
  return null;
}

/** The default name of one upload made of several files: "a.png and 2 more". */
export function uploadTitle(names: string[]): string {
  if (names.length <= 1) return names[0] ?? "Upload";
  return `${names[0]} and ${names.length - 1} more`;
}
