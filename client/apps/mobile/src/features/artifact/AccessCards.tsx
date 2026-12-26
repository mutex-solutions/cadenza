import { View } from "react-native";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { AccessCard } from "./AccessCard";
import type { useArtifactRequests } from "./useArtifactRequests";

/** These requests come from your own agents, even on something you can only view. */
export function AccessCards({ req, above, received }: { req: ReturnType<typeof useArtifactRequests>; above: number; received?: boolean }) {
  const opening = useOpeningTap(`${above} ${req.requests.map((r) => r.id).join()}`);
  return (
    <View {...opening}>
      {req.requests.map((r) => (
        <AccessCard received={received} key={r.id} req={r} session={req.sessionOf(r.session_id)} onDone={() => void req.reload()} />
      ))}
    </View>
  );
}
