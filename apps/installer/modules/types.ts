export type Engine = "postgres" | "mariadb";

/** A public web address the module needs, such as its website or API. */
export interface AddressDefinition {
  help?: string;
  key: string;
  label: string;
  placeholder: string;
  /** Port on 127.0.0.1 when the user brings their own reverse proxy. */
  localPort: number;
  /** Compose service and container port the address is routed to. */
  service: string;
  servicePort: number;
}

export interface InputDefinition {
  group: string;
  help?: string;
  key: string;
  label: string;
  placeholder?: string;
  required?: boolean;
  type: "text" | "email" | "number" | "password" | "url";
}

export interface DatabaseConnection {
  host: string;
  name: string;
  password: string;
  port: number;
  tls: boolean;
  user: string;
}

/** Everything a module can use to build its env files and services. */
export interface ModuleContext {
  commit: string;
  db: DatabaseConnection;
  input: (key: string) => string | undefined;
  /** Another module's context, when that module is installed too. */
  module: (id: string) => ModuleContext | undefined;
  redisHost: string;
  secret: (key: string) => string;
  /** Public origin of an address, without a trailing slash. */
  url: (key: string) => string;
  version: string;
}

export interface ServiceDefinition {
  build: { args?: Record<string, string>; context: string };
  command?: string[];
  /** Name of one of the module's env files. */
  env: string;
  healthcheck?: string[];
  /** Named volumes, as `name:/path`. */
  volumes?: string[];
}

/** A Next.js app that releases ship already built. */
export interface NextApp {
  path: string;
  /** Whether it uses `output: "standalone"`. */
  standalone: boolean;
}

export interface ModuleDefinition {
  /** Ask for the first admin's details, passed to `setup` on first install. */
  admin?: (admin: { email: string; name: string; password: string }) => Record<string, string>;
  addresses: AddressDefinition[];
  database: { engine: Engine; supportsTls: boolean };
  description: string;
  /**
   * Env files by name. A key set to undefined is removed from the file; keys the
   * module doesn't mention are the user's own and are kept.
   */
  env: (ctx: ModuleContext) => Record<string, Record<string, string | undefined>>;
  /** Paths in this repository that make up the module. Nothing else is downloaded. */
  files: string[];
  id: string;
  inputs: InputDefinition[];
  name: string;
  releaseTag: string;
  /**
   * Built in the release workflow and packed as `<path>/prebuilt`. The app's
   * Dockerfile uses that folder when it is there, and builds from source if not.
   */
  nextApps: NextApp[];
  /** Shown once the module is running. */
  nextSteps: (ctx: ModuleContext) => string[];
  /** Generated once, then kept for as long as the module's data is. */
  secrets: Record<string, () => string>;
  services: (ctx: ModuleContext) => Record<string, ServiceDefinition>;
  /** One-off container run before the module starts, on every install and update. */
  setup?: { command: string[]; service: string };
}
