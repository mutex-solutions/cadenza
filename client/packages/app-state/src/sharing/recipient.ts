/** Catch typos before sending. Only the source knows whether a handle exists. */
export function validHandle(name: string): boolean {
  return /^[a-z0-9][a-z0-9._-]{1,31}$/.test(name);
}

export function validEmail(address: string): boolean {
  return /^[^\s@<>;,]+@[^\s@<>;,]+\.[^\s@<>;,]+$/.test(address.trim());
}

export function recipientError(to: string): string {
  const name = to.trim().replace(/^@/, "").toLowerCase();
  return validHandle(name) || validEmail(to) ? "" : "Enter an @handle or an email address, like mai@example.com.";
}
