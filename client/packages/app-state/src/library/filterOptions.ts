// The choices of the Filter menu. Apart from filters.ts, which the library needs before its rows show.
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import type { Also, LibraryFilters, Who } from "./filters.ts";

export const WHO_OPTIONS: readonly { id: Who; label: string }[] = [
  { id: "all", label: "All" },
  { id: "yours", label: "Yours" },
  { id: "shared", label: "Shared with you" },
  { id: "agents", label: "From agents" },
];

interface AlsoOption {
  id: Also;
  label: string;
  hint: string;
}

/** Filter → Access: who can open it. */
export const ACCESS_OPTIONS: readonly AlsoOption[] = [
  { id: "only_you", label: "Only you", hint: "No one else can open it or see its title" },
  { id: "readable", label: "Agents can read", hint: "Other agents or CLIs can read it" },
  { id: "public", label: "Public", hint: "Has a public page" },
];

export const ALSO_OPTIONS: readonly AlsoOption[] = [
  { id: "approved", label: "Approved", hint: "You approved it" },
  { id: "archived", label: "Archived", hint: "What you or an agent archived" },
];

const SWITCHES = [...ACCESS_OPTIONS, ...ALSO_OPTIONS];

/** The switches that are on, in the order the menu shows them. */
export const alsoOn = (f: Pick<LibraryFilters, "also">): AlsoOption[] => SWITCHES.filter((o) => f.also.includes(o.id));

/** Whether this names one of the menu's switches. */
export const isAlso = (id: string): id is Also => SWITCHES.some((o) => o.id === id);

/** What an artifact only you can open is not. */
const OPEN: readonly Also[] = ["readable", "public"];

type Choices = Pick<LibraryFilters, "who" | "agent" | "also">;

/** One choice under Who; `agent` names one agent, in place of the others. What is shared with you is never only yours. */
export function chooseWho<F extends Choices>(f: F, who: Who, agent = ""): F {
  return { ...f, who: agent ? "all" : who, agent, also: who === "shared" ? f.also.filter((a) => a !== "only_you") : f.also };
}

/** Turns one switch on or off. Only you never stands beside what others can open: the last choice wins. */
export function toggleAlso<F extends Choices>(f: F, a: Also): F {
  if (f.also.includes(a)) return { ...f, also: f.also.filter((x) => x !== a) };
  if (a === "only_you") return { ...f, who: f.who === "shared" ? "all" : f.who, also: [...f.also.filter((x) => !OPEN.includes(x)), a] };
  return { ...f, also: [...f.also.filter((x) => x !== "only_you" || !OPEN.includes(a)), a] };
}

/** What a screen reader hears of a choice that turned others off: "Agents can read and Public are off.", or "". */
export function turnedOff(before: Choices, after: Choices): string {
  const chose = after.also.some((a) => !before.also.includes(a)) || (after.who === "shared" && before.who !== "shared");
  if (!chose) return "";
  const off = alsoOn(before).filter((o) => !after.also.includes(o.id));
  const names = off.map((o) => o.label);
  if (before.who === "shared" && after.who === "all" && !after.agent) names.push("Shared with you");
  const last = names.pop();
  if (!last) return "";
  return names.length ? `${names.join(", ")} and ${last} are off.` : `${last} is off.`;
}

/** Whether one of these servers knows the choices of one agent and Only you: such a server names its agents. */
export const knowsAgents = (counts: readonly (Partial<LibraryCounts> | undefined)[]): boolean => counts.some((c) => c?.agents);

/** The agents to choose from, by name. With one agent From agents says it already; the chosen one always shows. */
export function agentOptions(counts: readonly (Partial<LibraryCounts> | undefined)[], chosen: string): { id: string; label: string }[] {
  const ids = new Set(counts.flatMap((c) => c?.agents ?? []));
  if (ids.size < 2 && !chosen) return [];
  if (chosen) ids.add(chosen);
  const options = [...ids].map((id) => ({ id, label: agentLabel(id) }));
  options.sort((a, b) => a.label.localeCompare(b.label) || a.id.localeCompare(b.id));
  return options.map(({ id, label }, i) => {
    const repeated = options[i - 1]?.label === label || options[i + 1]?.label === label;
    return { id, label: repeated ? `${label} (${id})` : label };
  });
}
