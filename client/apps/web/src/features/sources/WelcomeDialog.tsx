/**
 * Welcome to Cadenza: pair a CLI first, then Cadenza Hosted, then another source; shown once, and again from Settings → Sources.
 * On your own server (Local mode) Cadenza Hosted means publishing public links from it: Settings → Sharing connects the
 * two. Elsewhere it means reading your Hosted library here, which needs https.
 */
import { PlainError } from "@cadenza/app-transport";
import { HOSTED_LINK_HOST } from "@cadenza/app-state";
import { Dialog, ErrorText, Icon } from "@cadenza/ui-web";
import { useEffect, useState } from "react";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { welcomePref } from "../../app/prefs.ts";
import { OLD_SERVER_NOTICE } from "../../app/unsentStore.ts";
import { useMachines } from "../../app/useMachines.ts";
import { useSources } from "./useSources.ts";
import "./registry.ts";

const PAIR = {
  first: "Install the CLI and run cadenza login on the computer where your agents work.",
  // Whoever just installed a server sees this while the installer pairs the same computer.
  home: "The installer pairs this computer by itself. For another computer, install the CLI there and run cadenza login.",
};

export default function WelcomeDialog() {
  const { sources, toaster } = useServices();
  // Give the warning its full reading time once the dialog no longer covers it.
  useEffect(() => {
    const notice = toaster.getState();
    if (notice?.text !== OLD_SERVER_NOTICE) return;
    toaster.hold(true);
    return () => {
      if (toaster.getState() === notice) toaster.hold(false);
    };
  }, [toaster]);
  const { hostedOff, homeMode } = useSources();
  const [error, setError] = useState("");
  // The installer pairs its computer while this is open.
  const paired = useMachines(true).length > 0;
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
      {/* One line takes the other's place, so the buttons stay under the pointer. A screen reader hears the new one. */}
      <div className="ob-pitch" role="status">
        {paired ? <b>Your CLI is paired. Start a new agent session.</b> : "Read what your agents make, and answer when they ask."}
      </div>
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
            <b>{paired ? "Pair another CLI" : "Pair a CLI"}</b>
            <small>{publish ? PAIR.home : PAIR.first}</small>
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
                  ? `Publish through ${HOSTED_LINK_HOST}. Your library stays here.`
                  : `Read your library at ${HOSTED_LINK_HOST} here, and what people share with you.`}
              </small>
            </span>
            <Icon name="chev" size={16} />
          </button>
        )}
      </div>
      {error && <ErrorText error={new PlainError(error)} />}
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
          {paired ? "Done" : "Not now"}
        </button>
      </div>
    </Dialog>
  );
}
