/** What the Share dialog is about, as each of its views needs it. */
export interface Shared {
  id: string;
  title: string;
  /** The artifact's own address, which only its owner opens. */
  link: string;
  /** The version on screen; omitted shares the latest. */
  version?: number;
  /** The latest version there is to share. */
  latest?: number;
  /** A line about what is given, e.g. that it is every page. */
  note?: string;
  /** Reads the copies again, after one was made or changed. */
  reload: () => void;
}
