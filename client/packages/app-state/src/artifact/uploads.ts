import { clipNameTitle, PlainError } from "@cadenza/app-transport";
/**
 * Upload checks before sending: the secret file names the server refuses (internal/media/secretname.go, the same
 * rule, tested with the same names) and its size limits (internal/media). The server checks again.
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
  "secrets.yaml",
  "secrets.yml",
  "kubeconfig",
]);
/** Refused as a name's last extension. */
const SECRET_EXTS = new Set(["pem", "key", "p12", "pfx", "jks", "keystore", "kdbx"]);
/** These mark a copy of the file named before them (server.pem.bak, prod.env.txt): the check reads the name without them. */
const COPY_EXTS = new Set(["bak", "backup", "old", "orig", "save", "tmp", "txt"]);
/** SSH private keys start with these (id_rsa.old, id_ed25519_work); their .pub halves are public. */
const SSH_KEYS = ["id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"];
/** .env names that end with these hold placeholders, not secrets. */
const ENV_EXAMPLES = new Set(["example", "sample", "template"]);

const MB = 1 << 20;

/**
 * A file's base name as the check compares it: lower case, no format characters or combining marks, fullwidth
 * forms and dot look-alikes folded, every kind of space and blank filler read as a space, then trimmed.
 */
function normalName(name: string): string {
  const folded = name
    .toLowerCase()
    .replace(/[\p{Cf}\p{M}]/gu, "")
    .replace(/[\uff01-\uff5e]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xff01 + 0x21))
    .replace(/[\u2024\ufe52]/g, ".")
    .replace(/[\t-\r\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\u115f\u1160\u3164\uffa0\u2800]/g, " ")
    .replace(/\\/g, "/")
    .replace(/[. /]+$/, "");
  return folded.slice(folded.lastIndexOf("/") + 1).replace(/^ +/, "");
}

/** The name without the endings a copy adds: .bak, .old, .txt and a trailing ~, as often as they repeat. */
function withoutCopyExts(name: string): string {
  let n = name;
  for (;;) {
    n = n.replace(/[. ~]+$/, "");
    const dot = n.lastIndexOf(".");
    if (dot <= 0 || !COPY_EXTS.has(n.slice(dot + 1))) return n;
    n = n.slice(0, dot);
  }
}

/**
 * True when a file name says it holds secrets.
 * @internal Exported for its tests.
 */
export function looksSecret(name: string): boolean {
  const n = withoutCopyExts(normalName(name));
  if (SECRET_NAMES.has(n) || n.endsWith(".env")) return true;
  if (/^\.env[._-]/.test(n)) return !ENV_EXAMPLES.has(n.slice(5));
  if (SSH_KEYS.some((k) => n.startsWith(k)) && !n.endsWith(".pub")) return true;
  const dot = n.lastIndexOf(".");
  return dot >= 0 && SECRET_EXTS.has(n.slice(dot + 1));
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
  if (files.length && !file) throw new PlainError("Choose a .cadenza file.");
  return file;
}

type Checked = { name: string; size: number; type: string };

/** How many megabytes its kind of file may have, when it has more. */
function overMb({ size, type }: Checked): number | undefined {
  const max = maxUploadBytes(type);
  return size > max ? max / MB : undefined;
}

/** Why a file can't be uploaded, in plain words, or null when it can. */
export function uploadProblem(file: Checked): string | null {
  if (looksSecret(file.name)) return `Looks like a secret (${file.name}). Not uploaded.`;
  const max = overMb(file);
  if (max) return `Over ${max} MB, the limit for this kind of file. Not uploaded.`;
  return file.size === 0 ? "The file is empty. Not uploaded." : null;
}

/** The same for a file attached to words, where nothing else names it. */
export function attachProblem(file: Checked): string | null {
  if (looksSecret(file.name)) return `${file.name} looks like a secret. Not added.`;
  const max = overMb(file);
  if (max) return `${file.name} is over ${max} MB, the limit for this kind of file. Not added.`;
  return file.size === 0 ? `${file.name} is empty. Not added.` : null;
}

/**
 * What a file is, in a word, by its name's ending: "MD", "PDF", or "File" when the name doesn't say.
 * A PDF is one by its type too. A library row names its file in the same way (fileExt on the server).
 */
export function fileKind(file: { name: string; type: string }): string {
  const ext = /\.(?=[^.]*[a-z])([a-z0-9]{1,8})$/i.exec(file.name)?.[1];
  return ext?.toUpperCase() ?? (file.type === "application/pdf" ? "PDF" : "File");
}

const PICTURE_ENDING = /(\S\s*)\.(?:png|jpe?g|webp|heic|heif|avif|gif|bmp|tiff?|svg|excalidraw)$/i;

/** The longest title the server takes, in characters (internal/usecase/library). */
const MAX_TITLE = 200;

/**
 * The default name of an upload: its file, or "a.pdf and 2 more". Pictures and drawings go without their last
 * extension. A picture may still have the extension it had before conversion.
 * A name that is too long for a title is cut before its ending.
 */
export function uploadTitle(names: string[]): string {
  const first = names[0]?.normalize().replace(PICTURE_ENDING, "$1") ?? "Upload";
  const more = names.length > 1 ? ` and ${names.length - 1} more` : "";
  return clipNameTitle(first, MAX_TITLE - more.length) + more;
}
