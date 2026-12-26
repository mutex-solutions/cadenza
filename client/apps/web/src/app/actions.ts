import { artifactPath } from "./router.tsx";

/** Actions the library's menus hand to the artifact screen as `?do=<action>`; it opens the dialog and drops the parameter. */
export type ArtifactAction = "share" | "access" | "rename" | "delete" | "leave";

const ARTIFACT_ACTIONS: readonly ArtifactAction[] = ["share", "access", "rename", "delete", "leave"];

export function artifactAction(id: string, action: ArtifactAction): string {
  return `${artifactPath(id)}?do=${action}`;
}

/** The action asked for in a query string, if it is one the artifact screen knows. */
export function requestedAction(search: string): ArtifactAction | null {
  const v = new URLSearchParams(search).get("do");
  return (ARTIFACT_ACTIONS as readonly string[]).includes(v ?? "") ? (v as ArtifactAction) : null;
}
