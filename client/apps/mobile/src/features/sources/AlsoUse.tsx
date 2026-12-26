import { View } from "react-native";
import { connectionLine } from "@cadenza/app-state";
import type { Also } from "../../app/useAlso";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { SwitchCell } from "../../ui/SwitchCell";

/**
 * While adding a source: what else to use it for. Settings sync for any source; public links when it is a Public
 * source and the phone is signed in to a Local one that can publish there.
 */
export function AlsoUse(props: {
  host: string;
  value: Also;
  onChange: (a: Also) => void;
  /** The names of the Local sources that would publish on this one; none hides Public links. */
  publishers: string[];
}) {
  const { host, value, publishers } = props;
  const who = publishers.length > 1 ? `${publishers.slice(0, -1).join(", ")} and ${publishers[publishers.length - 1]}` : publishers[0];
  return (
    <View>
      <SectionLabel first>Also use it for</SectionLabel>
      <CellGroup>
        <SwitchCell
          title="Settings sync"
          sub={`Keep this phone's settings on ${host}, so your other phones and browsers that sync through it match. Sign-ins never sync.`}
          value={value.sync}
          onChange={(sync) => props.onChange({ ...value, sync })}
          testID="also-sync"
        />
        {who ? (
          <SwitchCell
            title="Publish there"
            sub={connectionLine(who)}
            value={value.publish}
            onChange={(publish) => props.onChange({ ...value, publish })}
            testID="also-publish"
          />
        ) : null}
      </CellGroup>
    </View>
  );
}
