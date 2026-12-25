import { useEffect, useState } from "react";

/** The viewer's script as the phone kept it: null while it is being read, undefined when the page asks the server. */
export function useViewerScript(viewer?: () => Promise<string | undefined>): string | null | undefined {
  const [script, setScript] = useState<string | null | undefined>(viewer ? null : undefined);
  useEffect(() => {
    let live = true;
    const show = (js?: string) => {
      if (live) setScript(js);
    };
    void viewer?.().then(show, () => show());
    return () => {
      live = false;
    };
  }, [viewer]);
  return script;
}
