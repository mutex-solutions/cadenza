/**
 * Welcome to Cadenza (the mock's welcomeSheet), on a web app that can show
 * other servers: connect your own server, sign in to the hosted one, or do it
 * later. Shown once; Settings → Sources has "Show the welcome again".
 */
import { HOSTED_LINK_HOST } from "@cadenza/app-state";
import { Dialog, ErrorText, Icon } from "@cadenza/ui-web";
import { useState } from "react";
import { useServices } from "../../app/services.tsx";
import { welcomePref } from "../../app/prefs.ts";

export default function WelcomeDialog() {
  const { sources } = useServices();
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
            sources.setAdding(true);
          }}
        >
          <span className="ico" aria-hidden="true">
            <Icon name="machine" size={19} />
          </span>
          <span className="tx">
            <b>Connect your server</b>
            <small>Type its address.</small>
          </span>
          <Icon name="chev" size={16} />
        </button>
        <button type="button" className="bigopt" onClick={hosted}>
          <span className="ico" aria-hidden="true">
            <Icon name="globe" size={19} />
          </span>
          <span className="tx">
            <b>Sign in to {HOSTED_LINK_HOST}</b>
            <small>Hosted by us. See what people share with you.</small>
          </span>
          <Icon name="chev" size={16} />
        </button>
      </div>
      {error && <ErrorText error={new Error(error)} />}
      <button type="button" className="linkbtn ob-later" onClick={close}>
        Do it later
      </button>
    </Dialog>
  );
}
