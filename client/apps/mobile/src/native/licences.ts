import { assetText } from "./assetText";

/** THIRD_PARTY_LICENSES, which metro/licences.js puts into the app. */
export function licencesText(): Promise<string> {
  // eslint-disable-next-line @typescript-eslint/no-require-imports -- the bundler takes a file of the app only through require
  return assetText(require("../../assets/licences.txt"));
}
