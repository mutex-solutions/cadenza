// The choices of the Filter menu. Apart from filters.ts, which the library needs before its rows show.
import type { Also, LibraryFilters, Who } from "./filters.ts";

export const WHO_OPTIONS: readonly { id: Who; label: string }[] = [
  { id: "all", label: "All" },
  { id: "yours", label: "Yours" },
  { id: "agents", label: "From agents" },
  { id: "shared", label: "Shared with you" },
];

export const ALSO_OPTIONS: readonly { id: Also; label: string; hint: string }[] = [
  { id: "public", label: "Public", hint: "Has a public page" },
  { id: "readable", label: "Agents can read", hint: "Other agents or CLIs can read it" },
  { id: "approved", label: "Approved", hint: "You approved it" },
  { id: "archived", label: "Archived", hint: "What you or an agent archived" },
];

/** Turns one Also choice on or off. */
export function toggleAlso(f: LibraryFilters, a: Also): LibraryFilters {
  return { ...f, also: f.also.includes(a) ? f.also.filter((x) => x !== a) : [...f.also, a] };
}
