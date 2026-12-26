import { licenceParts } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { BackBar } from "../../app/shell/BackBar.tsx";
import text from "../../../../../../THIRD_PARTY_LICENSES?raw";
import { useServerCaps } from "./useServerCaps.ts";
import "./settings.css";

const PARTS = licenceParts(text);

/** The licences of the software and fonts in Cadenza. The text is in this page's own chunk, loaded when it is opened. */
export default function LicencesPage() {
  const { version } = useServerCaps();
  return (
    <>
      <BackBar to={version?.mode === "public" ? "/settings/account" : "/settings/server"} label={S.menu.settings} title="Licences" />
      <div className="set-page">
        <h1>Open-source licences</h1>
        <div className="set-licences">
          {PARTS.map((part, i) => (
            <div key={i}>{part}</div>
          ))}
        </div>
      </div>
    </>
  );
}
