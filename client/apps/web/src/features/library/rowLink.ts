import { artifactPath } from "../../app/router.tsx";

/** The address that opens an artifact, on this source or the one its list shows. */
export function rowLink(id: string, source?: string): string {
  return (source ?? location.origin) + artifactPath(id);
}
