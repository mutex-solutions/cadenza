import { View } from "react-native";
import type { Also } from "../../app/useAlso";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { Switch } from "../../ui/Switch";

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
        <Cell
          title="Settings sync"
          sub={`Keep this phone's settings on ${host}, so your other phones and browsers that sync through it match. Sign-ins never sync.`}
          right={
            <Switch value={value.sync} onChange={(sync) => props.onChange({ ...value, sync })} label="Settings sync" testID="also-sync" />
          }
        />
        {who ? (
          <Cell
            title="Public links"
            sub={`${who} ${publishers.length > 1 ? "publish" : "publishes"} your public links on ${host}, where people open them.`}
            right={
              <Switch
                value={value.publish}
                onChange={(publish) => props.onChange({ ...value, publish })}
                label="Public links"
                testID="also-publish"
              />
            }
          />
        ) : null}
      </CellGroup>
    </View>
  );
}
