import { needsUpdate } from "@cadenza/app-state";
import type { ApiError } from "@cadenza/app-transport";
import { StyleSheet } from "react-native";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { ClosedHead } from "./member/ClosedHead";
import type { Member } from "./member/useMembership";
import { UnreachedHead } from "./UnreachedHead";

interface Props {
  /** Its source is out of reach, and it wasn't saved here. */
  unreached: boolean;
  title?: string;
  source?: string;
  /** Somebody else's artifact, as the library knew it. */
  member?: Member;
  error: string;
  unavailable?: ApiError;
}

/** In place of an artifact that isn't on screen: loading, out of reach, closed, or what the server said. */
export function NotOpenHead({ unreached, title, source, member, error, unavailable }: Props) {
  const { colors } = useTheme();
  if (unreached) return <UnreachedHead title={title} sourceName={source} />;
  if (unavailable && member && !needsUpdate(unavailable)) return <ClosedHead owner={member.owner} />;
  const failed = !!error || !!unavailable;
  return (
    <LiveText quiet={!failed} style={[styles.note, { color: failed ? colors.danger : colors.muted }]}>
      {error || (unavailable ? errorText(unavailable) : "Loading…")}
    </LiveText>
  );
}

const styles = StyleSheet.create({ note: { fontFamily: MONO, fontSize: 14, padding: 16 } });
