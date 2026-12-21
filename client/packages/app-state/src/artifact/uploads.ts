/**
 * Upload checks before sending: the secret file names the CLI refuses (internal/cli/prepare/secrets.go) and the
 * server's size limits (internal/media). The server checks again.
 */

const SECRET_NAMES = new Set([
  ".env",
  "id_rsa",
  "id_dsa",
  "id_ecdsa",
  "id_ed25519",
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
]);
const SECRET_EXTS = new Set([".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx"]);
const ENV_EXAMPLES = new Set([".env.example", ".env.sample", ".env.template"]);

const MB = 1 << 20;

/**
 * True when a file name says it holds secrets.
 * @internal Exported for its tests.
 */
export function looksSecret(name: string): boolean {
  const base = (name.split(/[\\/]/).pop() ?? name).toLowerCase();
  const dot = base.lastIndexOf(".");
  const ext = dot > 0 ? base.slice(dot) : "";
  return SECRET_NAMES.has(base) || SECRET_EXTS.has(ext) || (base.startsWith(".env.") && !ENV_EXAMPLES.has(base));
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
