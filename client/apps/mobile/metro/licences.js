// Puts THIRD_PARTY_LICENSES into the app as a file, assets/licences.txt: Metro reads nothing outside client/. As a file
// it opens without a network and stays out of the app's own code, which has a size budget. The copy is made whenever the
// app is built and is not committed, so it is never behind.
const { existsSync, readFileSync, writeFileSync } = require("node:fs");
const path = require("node:path");

const LICENCES = path.join(__dirname, "../../../../THIRD_PARTY_LICENSES");
const COPY = path.join(__dirname, "../assets/licences.txt");

/** The settings with .txt as a kind of file the app can carry; makes the copy. */
function licences(config) {
  const text = readFileSync(LICENCES);
  if (!existsSync(COPY) || !readFileSync(COPY).equals(text)) writeFileSync(COPY, text);
  return { ...config, resolver: { ...config.resolver, assetExts: [...config.resolver.assetExts, "txt"] } };
}

module.exports = { licences };
