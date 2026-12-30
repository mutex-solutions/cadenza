/** The addresses of Keys for agents: /settings/agent-keys/<part>. */
export type KeyTab = "use" | "requests" | "computers";

const HOME = "/settings/agent-keys";
export const tabPath = (tab: KeyTab): string => `${HOME}/${tab}`;
export const requestPath = (id: string): string => `${HOME}/${encodeURIComponent(id)}`;
export const computerPath = (machine: string): string => `${HOME}/${encodeURIComponent(machine)}`;

export type KeyPlace = { tab: KeyTab; request?: string; machine?: string };

/** What the address names. A request's id begins with kr_, a computer's with m_. */
export function placeOf(part: string | undefined): KeyPlace {
  if (part?.startsWith("kr_")) return { tab: "requests", request: part };
  if (part?.startsWith("m_")) return { tab: "computers", machine: part };
  return { tab: part === "requests" || part === "computers" ? part : "use" };
}
