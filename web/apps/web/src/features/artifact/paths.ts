export { artifactPath } from "../../app/router.tsx";

export function editPath(id: string): string {
  return `/a/${encodeURIComponent(id)}/edit`;
}

export const NEW_CANVAS_PATH = "/new";
