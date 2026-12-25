// Types for the function-names config plugin (plain CommonJS, run by Expo at prebuild).
declare const plugin: ((config: unknown) => unknown) & { setHermesFlags: (gradle: string) => string };
export = plugin;
