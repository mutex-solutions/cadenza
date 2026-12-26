import type { SigninSettings } from "@cadenza/app-transport/api";

/** The switch controls where a password may be used, not whether the server accepts it. */
export function homePasswordControl(s: SigninSettings | null | undefined) {
  if (!s?.owner_password || typeof s.home_password !== "boolean") return null;
  const hint = s.home_password_locked ? "homeLocked" : s.home_password_blocked ? "homeBlocked" : undefined;
  const note = passwordNote(s);
  const on = s.home_password;
  const disabled = !!hint || (!on && note === "homeUnavailable");
  const warn = (on || !disabled) && note !== "homeUnavailable";
  const detail = hint && (on || note === "homeUnavailable") ? note : undefined;
  return { on, disabled, hint, note, detail, warn } as const;
}

function passwordNote(s: SigninSettings) {
  if (s.sso?.on && s.sso.only) return "homeUnavailable";
  if (s.owner_password_only) return "homeAlone";
  return s.password && s.passkey ? "homeWithPasskey" : "homeUnavailable";
}
