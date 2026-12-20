import { Linking } from "react-native";
import { serverAdminUrl } from "@cadenza/app-state";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import type { ServerInfo } from "./useServerInfo";

/** One source's Server section: address, version and, for admins of a Public server, a link to the web admin. */
export function ServerSection(props: { title: string; info: ServerInfo | null }) {
  const { serverUrl } = useApp();
  const host = new URL(serverUrl).host;
  const admin = props.info?.visible.serverAdmin;
  return (
    <>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup>
        <Cell title="Address" sub={host} subMono />
        {props.info?.version ? <Cell title="Version" sub={props.info.version} subMono /> : null}
        {admin ? (
          <Cell
            testID="server-admin"
            icon="gear"
            title="Server admin"
            sub="People, invites, sign-in and reports, in the browser"
            chevron
            onPress={() => void Linking.openURL(serverAdminUrl(serverUrl))}
          />
        ) : null}
      </CellGroup>
    </>
  );
}
