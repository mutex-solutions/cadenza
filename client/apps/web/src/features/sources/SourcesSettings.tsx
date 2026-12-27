// Servers shown in this browser's library, separate from the hosts Home publishes to.
import { useState } from "react";
import { Icon } from "@cadenza/ui-web";
import { welcomePref } from "../../app/prefs.ts";
import { navigate } from "../../app/router.tsx";
import { useServices, useSync } from "../../app/services.tsx";
import { useLibrary } from "../library/useLibrary.ts";
import { SourceDialog } from "./SourceDialog.tsx";
import { isAway, statusOf } from "./sourceModel.ts";
import { modeName, statusWord } from "./wording.ts";
import { useSources } from "./useSources.ts";

export function SourcesSettings() {
  const { sources } = useServices();
  const st = useSources();
  const [selected, select] = useState<string>();
  const home = useLibrary();
  const away = useSync(isAway);
  if (!st.enabled) return null;
  const rows = [
    { id: "home", name: st.homeName, host: location.host, mode: st.homeMode, status: statusOf(true, home, away) },
    ...st.sources.map(({ source, mode, status }) => ({ id: source.id, name: source.name, host: new URL(source.url).host, mode, status })),
  ];
  const current = rows.find((r) => r.id === selected);
  return (
    <section className="set-section" aria-labelledby="set-web-sources">
      <h2 id="set-web-sources" className="set-lbl">
        Sources
      </h2>
      <p className="set-note set-before">The servers whose libraries this browser shows.</p>
      <div className="set-cells">
        {rows.map(({ id, name, host, mode, status }) => (
          <button key={id} type="button" className="set-cell" onClick={() => select(id)}>
            <i className={`src-dot${status === "ok" ? "" : " off"}`} aria-hidden="true" />
            <span className="set-tx">
              <span className="set-ink">{name}</span>
              <small className="mono">
                {[host, modeName(mode), id === "home" && "this computer", statusWord(status)].filter(Boolean).join(" · ")}
              </small>
            </span>
            <Icon name="chev" size={16} />
          </button>
        ))}
        <button type="button" className="set-cell set-add" onClick={() => sources.setAdding(true)}>
          <Icon name="plus" size={18} /> Add a source
        </button>
      </div>
      <p className="set-note">
        Other servers’ sign-ins stay on this device.{" "}
        <button
          type="button"
          className="set-link"
          onClick={() => {
            welcomePref.set("again");
            navigate("/");
          }}
        >
          Show the welcome again
        </button>
      </p>
      {current && <SourceDialog key={current.id} {...current} onClose={() => select(undefined)} />}
    </section>
  );
}
