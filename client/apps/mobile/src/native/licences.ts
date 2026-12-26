import { assetText } from "./assetText";

/** The licences of what is in the app, written by `make notices`. */
export function licencesText(): Promise<string> {
  // eslint-disable-next-line @typescript-eslint/no-require-imports -- the bundler takes a file of the app only through require
  return assetText(require("../../assets/licences.txt"));
}
