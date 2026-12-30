import { sourceWords } from "@cadenza/app-state";
import { useEffect } from "react";
import { S } from "@cadenza/strings";
import { SourceScope, useShell } from "../../app/shell";
import type { SourcePage } from "../../lib/nav";
import { SettingPage } from "../../ui/SettingPage";
import { AccessPage } from "./AccessPage";
import { AccountPage } from "./AccountPage";
import { DevicesPage } from "./DevicesPage";
import { ServerPage } from "./ServerPage";
import { SettingsErrors } from "./settingsErrors";
import { SharingPage } from "./SharingPage";

const PAGES = { account: AccountPage, access: AccessPage, devices: DevicesPage, sharing: SharingPage, server: ServerPage };

/** One page of a source's settings, named after the source while there are several. It closes when its sign-in ends. */
export function SourcePageScreen({ sourceId, page }: { sourceId: string; page: SourcePage }) {
  const { sources, nav } = useShell();
  const conn = sources.conns[sourceId];
  const signedIn = !!conn?.signedIn;
  useEffect(() => {
    if (!signedIn) nav({ type: "pop" });
  }, [signedIn, nav]);
  const title = S.phoneSettings[page];
  const Page = PAGES[page];
  return (
    <SettingPage
      title={conn && (sources.list?.length ?? 0) > 1 ? `${title} · ${sourceWords(sources.list, conn.source)}` : title}
      onBack={() => nav({ type: "pop" })}
      testID={`${page}-page`}
    >
      {signedIn ? (
        <SourceScope sourceId={sourceId}>
          <SettingsErrors>
            <Page />
          </SettingsErrors>
        </SourceScope>
      ) : null}
    </SettingPage>
  );
}
