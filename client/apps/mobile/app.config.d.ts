// Types for app.config.js (plain CommonJS, read by Expo).
type Config = {
  version?: string;
  extra?: Record<string, unknown>;
  android?: { versionCode?: number; intentFilters?: unknown[]; [k: string]: unknown };
  ios?: { buildNumber?: string; associatedDomains?: string[]; [k: string]: unknown };
  [k: string]: unknown;
};
type Env = Record<string, string | undefined>;
declare const appConfig: ((arg: { config: Config }) => Config) & {
  withVersion: (config: Config, env: Env) => Config;
  withCommit: (config: Config, commit: string | undefined) => Config;
  withLinks: (config: Config, env: Env) => Config;
  withGoogleServices: (config: Config, env: Env, exists?: (path: string) => boolean) => Config;
  withUpdates: (config: Config, env: Env) => Config;
  withVariant: (config: Config, env: Env) => Config;
  LINK_PATHS: string[];
};
export = appConfig;
