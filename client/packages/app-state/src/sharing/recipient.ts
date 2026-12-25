/** Catch typos before sending. Only the source knows whether a handle exists. */
export function validHandle(name: string): boolean {
  return /^[a-z0-9][a-z0-9._-]{1,31}$/.test(name);
}

export function validEmail(address: string): boolean {
  return /^[^\s@<>;,]+@[^\s@<>;,]+\.[^\s@<>;,]+$/.test(address.trim());
}

/** A typed recipient as it is written, a bare handle with its @, and why it is none. */
export function readRecipient(typed: string): { name: string; wrong?: string } {
  const to = typed.trim();
  const handle = to.replace(/^@/, "");
  if (validHandle(handle.toLowerCase())) return { name: `@${handle}` };
  if (validEmail(to)) return { name: to };
  return { name: to, wrong: "Enter an @handle or an email address, like mai@example.com." };
}
