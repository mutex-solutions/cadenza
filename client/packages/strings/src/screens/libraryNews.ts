// The library's New button. Apart, because the web's first load doesn't need its words. Only what is new is called new.
const count = (n: number, one: string, many = `${one}s`) => (n ? [`${n} ${n === 1 ? one : many}`] : []);

/** "2 new artifacts and 1 update" */
const said = (fresh: number, changed: number) => [...count(fresh, "new artifact"), ...count(changed, "update")].join(" and ");

export const libraryNews = {
  said,
  /** "3 new", "1 update", "2 new, 1 update" */
  count: (fresh: number, changed: number) => [...count(fresh, "new", "new"), ...count(changed, "update")].join(", "),
  /** Both kinds, where there is no room for the two counts. */
  changes: (n: number) => `${n} changes`,
  show: " · Show",
  label: (fresh: number, changed: number) => `${said(fresh, changed)}. Show ${fresh + changed === 1 ? "it" : "them"}.`,
} as const;
