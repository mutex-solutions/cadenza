// What a search text says when it is a web address: a Cadenza link to open, or a server that could be added.
import { parseLink } from "./pastedLink.ts";

/** An address typed or pasted into the search. */
export interface TypedAddress {
  /** The server, with its port when there is one. */
  host: string;
  /** The server's address as typed: without a scheme when none was, so a private host still gets http://. */
  server: string;
  /** Whether it is a link to an artifact or a copy, not only a server. */
  link: boolean;
}

/** Endings of file names, which look like a host ("notes.md") but are what people search the library for. */
const FILE_ENDINGS = new Set(
  "cadenza css csv doc docx gif go htm html java jpeg jpg js json jsx log md mjs mov pdf php png ppt pptx py rb rs sh sql svg toml ts tsx txt wav webp xls xlsx xml yaml yml zip".split(
    " ",
  ),
);

/** Whether text without a scheme starts with a host: localhost, an IPv4 address, or a name whose ending isn't a file's. */
function startsWithHost(text: string): boolean {
  const name = /^([a-z0-9-]+(?:\.[a-z0-9-]+)*)(?::\d+)?(?:\/|$)/i.exec(text)?.[1]?.toLowerCase();
  if (!name) return false;
  if (name === "localhost" || /^\d+(\.\d+){3}$/.test(name)) return true;
  const ending = /\.([a-z]{2,})$/.exec(name)?.[1];
  return !!ending && !FILE_ENDINGS.has(ending);
}

/** Reads a search text as an address; null when it is ordinary words or another site's page. */
export function typedAddress(raw: string): TypedAddress | null {
  const text = raw.trim();
  const scheme = /^(https?|cadenza):\/\//i.test(text);
  if (!scheme && !startsWithHost(text)) return null;
  const link = parseLink(text);
  if (link) return { host: link.host, server: scheme ? new URL(link.url).origin : link.host, link: true };
  let u: URL;
  try {
    u = new URL(scheme ? text : `https://${text}`);
  } catch {
    return null;
  }
  if (!u.protocol.startsWith("http") || !u.host || u.username || u.password || u.pathname !== "/" || u.search || u.hash) return null;
  return { host: u.host, server: scheme ? u.origin : u.host, link: false };
}
