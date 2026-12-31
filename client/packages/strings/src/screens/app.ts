export const notUploaded = (n: number) => `${n} ${n === 1 ? "file" : "files"} not uploaded`;

export const app = {
  name: "Cadenza",
  loading: "Loading…",
  upload: (n: number) => `Getting ready to upload ${n} ${n === 1 ? "file" : "files"}…`,
  notUploaded,
  noFolders: "Folders can't be added. Choose the files inside.",
  skip: "Skip to content",
  notFound: (path: string) => `There's no page at ${path}.`,
  goLibrary: "Go to the library",
  loadFailed: "This page didn't load. Check your connection, then reload.",
  reload: "Reload",
  update: "Update Cadenza",
  updateNote: (source: string) => `${source} needs a newer version of this app. Update it where you installed it.`,
  dismissUpdate: "Dismiss the update notice",
  away: "Can't reach the server. Cadenza keeps trying.",
  elsewhere: "Something other than Cadenza is answering at this address. Reload to see it, but copy any unsaved text first.",
  needsReload: "Part of Cadenza needs a reload. Copy any unsaved text first.",
} as const;
