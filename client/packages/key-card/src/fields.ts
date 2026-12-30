// Rebuild each field in signed order. Extra properties fail the byte comparison.
import { isArgument, isWords } from "./text.ts";
import type { Field, KeyRequest } from "./types.ts";

export function readFields(raw: unknown): Field[] {
  if (!Array.isArray(raw) || raw.length < 1 || raw.length > 8) throw new Error("malformed");
  return raw.map((item: unknown) => {
    const { name, kind, label } = item as Record<string, unknown>;
    if (
      typeof name !== "string" ||
      typeof label !== "string" ||
      !isWords(label, 64) ||
      (kind !== "username" && kind !== "password" && kind !== "otp" && kind !== "token" && kind !== "other" && kind !== "passkey")
    )
      throw new Error("malformed");
    return { name, kind, label };
  });
}

/**
 * An IPv6 address in the one spelling Go writes, and with no IPv4 one in it. By hand: a phone's URL doesn't normalize.
 * The longest row of two zeros or more is left out, the first of equal ones.
 */
export function canonicalIPv6(host: string): boolean {
  const halves = host.split("::");
  if (halves.length > 2) return false;
  const [head = [], tail = []] = halves.map((half) => (half ? half.split(":") : []));
  const left = 8 - head.length - tail.length;
  if (halves.length === 2 ? left < 1 : left !== 0) return false;
  const groups = [...head, ...Array<string>(left).fill("0"), ...tail];
  if (!groups.every((group) => /^(0|[1-9a-f][0-9a-f]{0,3})$/.test(group))) return false;
  if (groups.slice(0, 6).join(":") === "0:0:0:0:0:ffff") return false;
  let [at, longest] = [0, 1];
  for (let from = 0; from < 8; from++) {
    let to = from;
    while (groups[to] === "0") to++;
    if (to - from > longest) [at, longest] = [from, to - from];
  }
  const short = longest > 1 ? `${groups.slice(0, at).join(":")}::${groups.slice(at + longest).join(":")}` : groups.join(":");
  return short === host;
}

function canonicalSite(site: string): boolean {
  if (site.length > 300) return false;
  const parts = /^(https?)[:][/][/]([a-z0-9.-]+|\[[a-f0-9:]+\])(?::([1-9][0-9]{0,4}))?$/.exec(site);
  if (!parts) return false;
  const [, scheme, host, port] = parts;
  if (!host || host.length > 253 || (port && (Number(port) > 65535 || port === (scheme === "http" ? "80" : "443")))) return false;
  if (scheme === "http") return ["localhost", "127.0.0.1", "[::1]"].includes(host);
  if (host.startsWith("[")) return canonicalIPv6(host.slice(1, -1));
  const labels = host.split(".");
  if (/^(?:[0-9]+|0x[0-9a-f]*)$/.test(labels.at(-1) ?? ""))
    return labels.length === 4 && labels.every((s) => /^(0|[1-9][0-9]{0,2})$/.test(s) && Number(s) <= 255);
  return labels.every((s) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(s));
}

export function validPlan(r: KeyRequest): boolean {
  const fill = r.method === "fill";
  if (fill) {
    if (
      !canonicalSite(r.site) ||
      r.argv.length ||
      r.vars.length ||
      r.system ||
      r.settings ||
      r.input ||
      r.program ||
      r.folder ||
      (r.submit && !/^[A-Za-z0-9_-]{1,128}$/.test(r.submit))
    )
      return false;
  } else if (
    r.site ||
    r.submit ||
    r.keeps ||
    (r.input && r.method !== "env") ||
    !r.argv[0] ||
    !r.program.startsWith("/") ||
    !r.folder.startsWith("/")
  )
    return false;
  const seen = new Set<string>();
  for (const { kind, name } of r.fields) {
    if (kind === "otp" && (r.fields.length !== 1 || r.duration !== 0 || r.deadline - r.asked > 120)) return false;
    if (kind === "passkey")
      return fill && r.fields.length === 1 && r.duration === 0 && !r.submit && name === "" && !r.swap && !r.unlocked && !r.keeps;
    if (fill && name === "") continue;
    if (seen.has(name)) return false;
    seen.add(name);
    if (fill ? name === r.submit || !/^(?:name=)?[A-Za-z0-9_-]{1,128}$/.test(name) : !/^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(name))
      return false;
  }
  // A variable stands for itself: never in the place of a key, and never twice. Which names a helper refuses, it knows.
  if (r.method === "stdin") seen.clear();
  return (
    r.vars.length <= 16 &&
    r.vars.every((variable) => {
      const [, name = "", value = ""] = /^([A-Za-z_][A-Za-z0-9_]{0,63})=([^]*)$/.exec(variable) ?? [];
      return name !== "" && isArgument(value, 8192) && !seen.has(name) && seen.add(name);
    })
  );
}
