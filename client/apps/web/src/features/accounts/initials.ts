/** Two letters for an account's badge: "MT" for Mai Tran, "AL" for alex.le@acme.dev. */
export function initials(name: string): string {
  const parts = name.split(/[\s@._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "?") + (parts[1]?.[0] ?? "")).toUpperCase();
}
