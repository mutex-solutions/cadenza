// Types for the notification-tap config plugin (plain CommonJS, run by Expo at prebuild).
declare const plugin: ((config: unknown) => unknown) & { setNotificationTap: (source: string) => string };
export = plugin;
