/**
 * Addresses of the artifact screens (plan §5.2: every artifact has an
 * address; Back, Forward, reload and shared links work).
 */
export type ArtifactRoute = { name: "artifact"; id: string } | { name: "edit"; id: string } | { name: "new-canvas" };

export function artifactPath(id: string): string {
  return `/a/${encodeURIComponent(id)}`;
}

export function editPath(id: string): string {
  return `/a/${encodeURIComponent(id)}/edit`;
}

export const NEW_CANVAS_PATH = "/new";

/** The artifact screen a path points at, or null when it's someone else's. */
export function matchArtifact(path: string): ArtifactRoute | null {
  const p = path.replace(/\/+$/, "");
  if (p === NEW_CANVAS_PATH) return { name: "new-canvas" };
  const m = /^\/a\/([^/]+)(\/edit)?$/.exec(p);
  if (!m?.[1]) return null;
  try {
    const id = decodeURIComponent(m[1]);
    return m[2] ? { name: "edit", id } : { name: "artifact", id };
  } catch {
    return null;
  }
}
