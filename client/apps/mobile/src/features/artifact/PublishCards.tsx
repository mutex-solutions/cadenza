import { PublishCard } from "./PublishCard";
import type { useArtifactRequests } from "./useArtifactRequests";

/** The publish and send requests of one artifact. `above` counts the cards over them: when one goes, the next moves up under your finger. */
export function PublishCards({ req, above }: { req: ReturnType<typeof useArtifactRequests>; above: number }) {
  return req.publishes.map((r, i) => (
    <PublishCard key={r.id} req={r} above={above + i} session={req.sessionOf(r.session_id)} onDone={() => void req.reload()} />
  ));
}
