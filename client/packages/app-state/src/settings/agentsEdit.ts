// Settings → Access → "Agents may edit": whether your agents edit each other's work without asking. A server before
// 0.3.4 doesn't send the choice, and then the apps don't show it.

/** One choice of "Agents may edit". */
export interface AgentsEditChoice {
  value: string;
  title: string;
  help: string;
}

export const agentsEditTitle = "Agents may edit";

export const AGENTS_EDIT: readonly AgentsEditChoice[] = [
  { value: "own", title: "Only their own work", help: "Another session asks you first, also a new one after /clear." },
  {
    value: "each_other",
    title: "Each other's work too",
    help: "No asking for what an agent made and they can read. Your canvases always ask.",
  },
];

/** The choice the server sent, or nothing when it doesn't know the setting. */
export function agentsEditOf(access: { agents_edit?: string }): string | undefined {
  return AGENTS_EDIT.some((c) => c.value === access.agents_edit) ? access.agents_edit : undefined;
}

/** The message after changing the choice. */
export function agentsEditChangedMessage(value: string): string {
  return value === "each_other" ? "Agents edit each other's work too" : "Agents edit only their own work";
}
