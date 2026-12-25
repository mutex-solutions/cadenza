import * as Clipboard from "expo-clipboard";
import { useShell } from "../../app/shell";

/** Puts a link on the clipboard and says so. */
export function useCopyLink(): (link: string, said?: string) => Promise<void> {
  const { toast } = useShell();
  return async (link, said = "Link copied") => {
    await Clipboard.setStringAsync(link);
    toast(said);
  };
}
