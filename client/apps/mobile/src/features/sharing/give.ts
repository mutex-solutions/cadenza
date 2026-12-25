/** What every step of Share works with. */
import type { ShareCopies, ShareSource } from "@cadenza/app-state";

export interface GiveProps {
  id: string;
  here: ShareSource;
  data: ShareCopies;
  /** The version to give; omitted means the latest. */
  version?: number;
  /** The latest version there is. */
  latest?: number;
  /** Something was given, changed or taken back: read it all again. */
  onChanged: () => void;
}
