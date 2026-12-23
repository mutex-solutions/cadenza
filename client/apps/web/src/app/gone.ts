/** What the app says when an event means something you had went away ("… took back …"), or null. */
export function goneLine(kind: string): string | null {
  return kind === "copy.taken_back" ? "Someone took back a copy they shared with you. It doesn't open any more." : null;
}
