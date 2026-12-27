// Settings → Access → "Agents can edit": whether your agents edit each other's work without asking. A server before
// 0.3.5 doesn't send the choice, and then the apps don't show it.

/** One choice of "Agents can edit". */
export interface AgentsEditChoice {
  value: string;
  title: string;
  help: string;
}

export const agentsEditTitle = "Agents can edit";

export const AGENTS_EDIT: readonly AgentsEditChoice[] = [
  { value: "own", title: "Only their own work", help: "Other sessions ask you first, including a new one after /clear." },
  {
    value: "each_other",
    title: "Each other's work too",
    help: "Agents can edit any agent's work they can read, without asking. Editing your notes always asks.",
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
