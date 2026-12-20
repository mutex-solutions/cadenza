/**
 * Welcome to Cadenza (the mock's welcomeSheet), on a web app that can show
 * other servers. This web app already comes from your server, so the first
 * step is pairing a CLI; signing in to Cadenza Hosted (never when the server
 * turned it off) and adding another source are the extras. Shown once;
 * Settings → Sources has "Show the welcome again".
 */
import { HOSTED_LINK_HOST } from "@cadenza/app-state";
import { Dialog, ErrorText, Icon } from "@cadenza/ui-web";
import { useState } from "react";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { welcomePref } from "../../app/prefs.ts";
import { useSources } from "./useSources.ts";

export default function WelcomeDialog() {
  const { sources } = useServices();
  const { hostedOff } = useSources();
  const [error, setError] = useState("");
  const close = () => welcomePref.set("done");
  const hosted = () => {
    const r = sources.add(`https://${HOSTED_LINK_HOST}`);
    if (!r.ok) return setError(r.error);
    close();
    void sources.signIn(r.source.id);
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
            <small>Run cadenza login on your computer; its agents post here.</small>
          </span>
          <Icon name="chev" size={16} />
        </button>
        {!hostedOff && (
          <button type="button" className="bigopt" onClick={hosted}>
            <span className="ico" aria-hidden="true">
              <Icon name="globe" size={19} />
            </span>
            <span className="tx">
              <b>Sign in to Cadenza Hosted</b>
              <small>Hosted by us at {HOSTED_LINK_HOST}. See what people share with you.</small>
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
