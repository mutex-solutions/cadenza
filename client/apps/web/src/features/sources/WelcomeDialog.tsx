/**
 * Welcome to Cadenza: pair a CLI first, then Cadenza Hosted, then another source; shown once, and again from Settings → Sources.
 * On your own server (Local mode) Cadenza Hosted means publishing public links from it: Settings → Sharing connects the
 * two. Elsewhere it means reading your Hosted library here, which needs https.
 */
import { HOSTED_LINK_HOST } from "@cadenza/app-state";
import { Dialog, ErrorText, Icon } from "@cadenza/ui-web";
import { useState } from "react";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { welcomePref } from "../../app/prefs.ts";
import { useSources } from "./useSources.ts";
import "./registry.ts";

export default function WelcomeDialog() {
  const { sources } = useServices();
  const { hostedOff, homeMode } = useSources();
  const [error, setError] = useState("");
  const close = () => welcomePref.set("done");
  const onHosted = location.hostname === HOSTED_LINK_HOST;
  const publish = homeMode === "local";
  const hosted = () => {
    if (publish) {
      close();
      navigate("/settings/sharing?connect=hosted");
      return;
    }
    if (!window.isSecureContext) {
      close();
      window.open(`https://${HOSTED_LINK_HOST}`, "_blank", "noopener");
      return;
    }
    const r = sources.full.add(`https://${HOSTED_LINK_HOST}`);
    if (!r.ok) return setError(r.error);
    close();
    void sources.full.signIn(r.source.id);
  };
  return (
    <Dialog title="Welcome to Cadenza" onClose={close}>
      <p className="ob-pitch">Read what your agents make, and answer when they ask.</p>
      <div className="bigopts">
        <button
          type="button"
          className="bigopt"
          onClick={() => {
            close();
            navigate("/settings/clients?pair");
          }}
        >
          <span className="ico" aria-hidden="true">
            <Icon name="machine" size={19} />
          </span>
          <span className="tx">
            <b>Pair a CLI</b>
            <small>Install the CLI and run cadenza login on the computer where your agents work.</small>
          </span>
          <Icon name="chev" size={16} />
        </button>
        {!hostedOff && !onHosted && (
          <button type="button" className="bigopt" onClick={hosted}>
            <span className="ico" aria-hidden="true">
              <Icon name="globe" size={19} />
            </span>
            <span className="tx">
              <b>{publish ? "Connect Cadenza Hosted" : "Sign in to Cadenza Hosted"}</b>
              <small>
                {publish
                  ? `Publish your public links through ${HOSTED_LINK_HOST}. Your library stays here.`
                  : `Read your library at ${HOSTED_LINK_HOST} here, and what people share with you.`}
              </small>
            </span>
            <Icon name="chev" size={16} />
          </button>
        )}
      </div>
      {error && <ErrorText error={new Error(error)} />}
      <div className="ob-foot">
        <button
          type="button"
          className="linkbtn"
          onClick={() => {
            close();
            sources.setAdding(true);
          }}
        >
          Add another source
        </button>
        <button type="button" className="linkbtn" onClick={close}>
          Do it later
        </button>
      </div>
    </Dialog>
  );
}
