import { useContext } from "react";
import * as Clipboard from "expo-clipboard";
import { SaidContext, useSay } from "./said";

/** Reserve the clipboard at the press, before asking the server for the address. */
export function useBeginCopy() {
  const sheet = useContext(SaidContext);
  const say = useSay();
  return () => {
    const current = sheet?.beginCopy();
    return async (link: string, said = "Link copied") => {
      if (current && !current()) return;
      await Clipboard.setStringAsync(link);
      if (!current || current()) say(said);
    };
  };
}

/** For addresses already at hand. */
export function useCopyLink() {
  const begin = useBeginCopy();
  return (link: string, said?: string) => begin()(link, said);
}
