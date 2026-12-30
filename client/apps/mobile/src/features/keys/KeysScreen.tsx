/** Asks the source again when its keys are opened, and leaves when it doesn't offer them (any more). */
import { useEffect, useState } from "react";
import { askKeys } from "@cadenza/app-state/keys/switch";
import { useApp } from "../../context";
import { EdgeSwipe } from "../../ui/EdgeSwipe";
import { useKeyScreens } from "./useKeyScreens";

/** signedOut: the sign-in it was opened with is over, so nothing of its keys is shown whatever it says. */
export function KeysScreen({ signedOut, ...props }: { machine?: string; request?: string; signedOut?: boolean; onBack: () => void }) {
  const { client, serverUrl } = useApp();
  const [asked, setAsked] = useState<object>();
  // To have asked another sign-in or another source is not enough.
  const answered = signedOut || asked === client;
  const { screens, loading } = useKeyScreens(client, answered && !signedOut ? serverUrl : undefined);
  const gone = answered && !screens && !loading;
  const { onBack } = props;
  useEffect(() => {
    if (signedOut) return;
    let live = true;
    void askKeys(client).then(() => live && setAsked(client));
    return () => {
      live = false;
    };
  }, [client, signedOut]);
  useEffect(() => {
    if (gone) onBack();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once each time they are gone; onBack is new with every draw
  }, [gone]);
  return screens ? <screens.KeySettings {...props} /> : <EdgeSwipe onSwipe={onBack} />;
}
