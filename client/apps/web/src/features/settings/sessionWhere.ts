/** Where an agent session works, for the small line under its name in Settings. */
import { repoName } from "@cadenza/app-state";
import type { Session } from "@cadenza/app-transport/api";

/** Its repo by its short name ("shop-web"), never its git URL, or the last two parts of its folder. */
export function sessionWhere(s: Session): string {
  if (s.repo) return repoName(s.repo);
  return (s.cwd ?? "").split("/").filter(Boolean).slice(-2).join("/");
}
