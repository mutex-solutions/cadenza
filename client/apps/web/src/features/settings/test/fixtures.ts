import type { Grant, Machine, Session } from "@cadenza/app-transport/api";
import type { Routes } from "../../../app/test/helpers.tsx";

export const machine = (id: string, name: string): Machine => ({
  id,
  name,
  created_at: 1,
  last_seen_at: Date.now() - 120_000,
  sessions: 0,
});

export const session = (id: string, machineId: string, extra: Partial<Session> = {}): Session => ({
  id,
  machine_id: machineId,
  machine: "vm-01",
  agent: "claude-code",
  created_at: Date.now() - 3_600_000,
  last_used_at: Date.now() - 60_000,
  ...extra,
});

export const grant = (id: string, artifact: string, scope: string, subject: string, origin = "direct"): Grant => ({
  id,
  artifact_id: artifact,
  scope,
  subject_id: subject,
  can_edit: false,
  origin,
  created_at: Date.now(),
});

/** Every read Settings makes, answering with an empty server unless overridden. */
export function settingsRoutes(over: Routes = {}): Routes {
  return {
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
    "GET /api/v1/grants": () => ({ body: { grants: [] } }),
    "GET /api/v1/mutes": () => ({ body: { mutes: [] } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/library": () => ({ body: { items: [], as_of: 1 } }),
    "GET /api/v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: true } }),
    "GET /api/v1/devices": () => ({ body: { devices: [] } }),
    "GET /api/v1/notifications": () => ({ body: { items: [] } }),
    "GET /api/v1/notifications/settings": () => ({
      body: {
        question: true,
        review: true,
        request: true,
        publish: true,
        private_titles: true,
        quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
      },
    }),
    "GET /api/v1/retention": () => ({ body: { archived_days: 0, grace_days: 7 } }),
    "GET /api/v1/discover/pending": () => ({ body: { pending: [] } }),
    "GET /api/v1/version": () => ({ body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false } }),
    ...over,
  };
}
