// What the phone keeps of a server's notification settings, as it stands in its storage.
import type { Shows } from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";

type Quiet = NotificationSettings["quiet"];

/** Only what the person pressed; everything else stays as each server has it. */
export type NotifyChange = Partial<Pick<NotificationSettings, "question" | "review" | "request" | "publish">> & {
  shows?: Shows;
  quiet?: Partial<Quiet>;
};

/** What the phone keeps of one server. owed: set here, and not taken by the server yet. */
export interface KeptNotify {
  seen?: NotificationSettings;
  owed?: NotifyChange;
  /** Beside an owed choice of what shows: the number of the settings it was made on (shows_rev). */
  owedOn?: number;
}

export function parseKeptNotify(text: string | null): KeptNotify {
  try {
    const kept = JSON.parse(text ?? "{}") as KeptNotify | null;
    return kept && typeof kept === "object" ? kept : {};
  } catch {
    return {};
  }
}
