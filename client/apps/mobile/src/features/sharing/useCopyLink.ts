import * as Clipboard from "expo-clipboard";
import { useSay } from "./said";

/** Puts a link on the clipboard and says so. */
export function useCopyLink(): (link: string, said?: string) => Promise<void> {
  const say = useSay();
  return async (link, said = "Link copied") => {
    await Clipboard.setStringAsync(link);
    say(said);
  };
}
