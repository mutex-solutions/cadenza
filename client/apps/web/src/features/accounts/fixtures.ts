import type { AdminUser } from "@cadenza/app-state/web";
import type { Me } from "@cadenza/app-transport/api";

/** Test data for the accounts screens. */
export const meOwner: Me = { owner_id: "o_1", role: "owner", email: "long@acme.dev", name: "Long", mode: "public" };

export function account(id: string, name: string, role: string, extra: Partial<AdminUser> = {}): AdminUser {
  return {
    id,
    name,
    email: `${id}@acme.dev`,
    role,
    suspended: false,
    status: "active",
    created_at: 1,
    last_active_at: 0,
    usage: { artifacts: 3, bytes: 2 * 1024 * 1024, machines: 1, max_artifacts: 0, max_bytes: 0 },
    ...extra,
  };
}
