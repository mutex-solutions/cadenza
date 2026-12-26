// The app shows the licences of what is in it: assets/licences.txt, written by `make notices`. It is a file, so that it opens
// without a network and stays out of the app's own code, which has a size budget. licences/code.txt lists the packages in
// that code. A build with a package that is not in the list fails, for Android, for iPhone and for an update over the air.
const { readFileSync, writeFileSync } = require("node:fs");
const path = require("node:path");

const LIST = path.join(__dirname, "../licences/code.txt");

/** The packages whose files are among these paths, as name@version. */
function packagesOf(files, versionIn = (dir) => JSON.parse(readFileSync(path.join(dir, "package.json"), "utf8")).version) {
  const found = new Map();
  for (const file of files) {
    const dir = /^\0/.test(file) ? null : /^.*[\\/]node_modules[\\/](?:@[^\\/]+[\\/])?[^\\/]+(?=[\\/])/.exec(file)?.[0];
    if (!dir || found.has(dir)) continue;
    const name = dir.replaceAll("\\", "/").split("/node_modules/").at(-1);
    found.set(dir, `${name}@${versionIn(dir)}`);
  }
  return [...new Set(found.values())].sort();
}

const listed = () => readFileSync(LIST, "utf8").split("\n").filter(Boolean);

/** Fails for packages that are not in the list. */
function requireListed(packages, list = listed()) {
  const missing = packages.filter((p) => !list.includes(p));
  if (missing.length > 0)
    throw new Error(
      `The app shows no licence for ${missing.join(", ")}. Write the lists again: node apps/mobile/licences/update.mjs in client/, then make notices.`,
    );
}

/** The settings with .txt as a kind of file the app can carry, and the check of what goes into the app's code. */
function licences(config) {
  const write = config.serializer.customSerializer;
  return {
    ...config,
    resolver: { ...config.resolver, assetExts: [...config.resolver.assetExts, "txt"] },
    serializer: {
      ...config.serializer,
      customSerializer: (entry, before, graph, options) => {
        const packages = packagesOf([...before.map((m) => m.path), ...graph.dependencies.keys()]);
        // While developing, a new package may come before its licence.
        if (process.env.CADENZA_LICENCE_PARTS)
          writeFileSync(`${process.env.CADENZA_LICENCE_PARTS}.${graph.transformOptions.platform}`, packages.join("\n"));
        else if (!options.dev) requireListed(packages);
        return write(entry, before, graph, options);
      },
    },
  };
}

module.exports = { licences, packagesOf, requireListed };
