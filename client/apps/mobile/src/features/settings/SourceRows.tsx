import { levelTitle } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import type { Screen, SourcePage } from "../../lib/nav";
import { CellGroup } from "../../ui/CellGroup";
import { breaksAtDots, SettingRow } from "../../ui/SettingRow";
import type { IconName } from "../../ui/icons";
import { useServerFacts } from "./serverFacts";
import { useServerInfo } from "./useServerInfo";

const W = S.phoneSettings;

/** A signed-in source's settings, a row a page. Inside its SourceScope. */
export function SourceRows(props: { onOpen: (screen: Screen) => void }) {
  const { client, sourceId } = useApp();
  const { sources } = useShell();
  const facts = useServerFacts(client);
  const info = useServerInfo();
  const isPublic = info ? info.caps.mode === "public" : sources.modes?.[sourceId] === "Public";
  const row = (page: SourcePage, icon: IconName, title: string, value?: string, bad?: boolean) => (
    <SettingRow
      icon={icon}
      title={title}
      value={value}
      bad={bad}
      chevron
      onPress={() => props.onOpen({ name: "source-setting", source: sourceId, page })}
      testID={`row-${page}`}
    />
  );
  return (
    <CellGroup>
      {isPublic || facts.emailWaits ? row("account", "me", W.account, facts.email ? breaksAtDots(facts.email) : undefined) : null}
      {row("access", "lock", W.access, facts.level ? levelTitle(facts.level) : undefined)}
      {row("devices", "key", W.devices, facts.waiting ? W.waiting(facts.waiting) : facts.devices?.toString(), !!facts.waiting)}
      {isPublic || info?.visible.publicCopies !== false
        ? // One name fits beside it; of several none is the one.
          row(
            "sharing",
            "people",
            W.sharing,
            facts.hostLost ? W.disconnected : facts.hosts?.length === 1 ? facts.hosts[0] : undefined,
            facts.hostLost,
          )
        : null}
      {row("server", "data", W.server, facts.full ?? facts.used, !!facts.full)}
    </CellGroup>
  );
}
