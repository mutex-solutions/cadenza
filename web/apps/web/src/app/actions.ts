import { artifactPath } from "./router.tsx";

/**
 * Actions the library's menus hand to the artifact screen. The row ⋯ menu
 * opens the artifact with `?do=<action>`; the artifact screen opens the
 * matching dialog and drops the parameter (navigate with replace).
 */
export type ArtifactAction = "share" | "access" | "rename" | "delete";

const ARTIFACT_ACTIONS: readonly ArtifactAction[] = ["share", "access", "rename", "delete"];

/** The address that opens an artifact with one of its dialogs. */
export function artifactAction(id: string, action: ArtifactAction): string {
  return `${artifactPath(id)}?do=${action}`;
}

/**
 * The action asked for in a query string, if it is one the artifact screen knows.
 * @internal Exported for its tests.
 */
export function requestedAction(search: string): ArtifactAction | null {
  const v = new URLSearchParams(search).get("do");
  return (ARTIFACT_ACTIONS as readonly string[]).includes(v ?? "") ? (v as ArtifactAction) : null;
}
