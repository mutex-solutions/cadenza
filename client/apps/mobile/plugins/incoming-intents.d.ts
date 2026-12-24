// Types for the incoming-intents config plugin (plain CommonJS, run by Expo at prebuild).
declare const plugin: ((config: unknown) => unknown) & { setIncomingIntents: (source: string) => string };
export = plugin;
