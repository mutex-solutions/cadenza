// What the apps use of sources: their addresses, which of them are signed in, and which links are a source's own.
export { confirmPage, fileFrom, ownFileAddress, ownFileLink, uploadTo } from "./linkPlaces.ts";
export { pageFrom } from "./pageFrom.ts";
export { capabilitiesOf, signInTitle, type Capabilities } from "./capabilities.ts";
export { HOSTED_LINK_HOST, HOSTED_URL, isHostedAddress, sourceId } from "./address.ts";
export {
  addSource,
  orderSources,
  parseSources,
  markRemovedElsewhere,
  removeSource,
  renameSource,
  serializeSources,
  moveSource,
  sourceForUrl,
} from "./sources.ts";
export { sourceHint, sourceWords } from "./sourceWords.ts";
export type { Source } from "./sources.ts";
export { checkServerUrl } from "./url.ts";
export { isLanHost, isPrivateHost } from "./hosts.ts";
export { ofSignedIn } from "./signedIn.ts";
export { keepChosen, type Chosen } from "./chosen.ts";
