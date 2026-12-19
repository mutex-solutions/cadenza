/** What the app says when an event means something you had went away (the mock's "… took back …"), or null. */
export function goneLine(kind: string): string | null {
  return kind === "copy.taken_back" ? "Someone took back what they shared with you. It's no longer in your library." : null;
}
