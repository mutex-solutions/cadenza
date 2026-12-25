/** A file as a data: URL, as Vitest gives it to tests that look into a picture. */
declare module "*?inline" {
  const url: string;
  export default url;
}
