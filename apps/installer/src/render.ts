import { findModule } from "../modules";
import type {
  DatabaseConnection,
  Engine,
  ModuleContext,
} from "../modules/types";
import { activeModules } from "./state";
import type { ModuleState, State } from "./state";

export const PROJECT = "bytepanel";

const ENGINES: Record<
  Engine,
  {
    env: (rootPassword: string) => Record<string, string>;
    healthcheck: string[];
    image: string;
    port: number;
    volume: string;
  }
> = {
  mariadb: {
    env: (rootPassword) => ({ MARIADB_ROOT_PASSWORD: rootPassword }),
    healthcheck: [
      "CMD",
      "healthcheck.sh",
      "--connect",
      "--innodb_initialized",
    ],
    image: "mariadb:10.11",
    port: 3306,
    volume: "/var/lib/mysql",
  },
  postgres: {
    env: (rootPassword) => ({ POSTGRES_PASSWORD: rootPassword }),
    // Over TCP, because the image's first-run setup only listens on a socket.
    healthcheck: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "postgres"],
    image: "postgres:17-alpine",
    port: 5432,
    volume: "/var/lib/postgresql/data",
  },
};

export const databaseService = (owner: string) => `${owner}-db`;
export const volumeName = (name: string) => `${PROJECT}_${name}`;

/** The module whose database server this module uses, if the installer runs it. */
export const databaseOwner = (
  id: string,
  module: ModuleState
): string | undefined => {
  if (module.database.mode === "external") {
    return;
  }
  return module.database.mode === "own" ? id : module.database.with;
};

/** Database servers that running modules need, by owner. */
export const activeDatabases = (state: State): string[] => [
  ...new Set(
    activeModules(state).flatMap(([id, m]) => databaseOwner(id, m) ?? [])
  ),
];

export const connection = (id: string, module: ModuleState): DatabaseConnection => {
  if (module.database.mode === "external") {
    const { host, name, password, port, tls, user } = module.database;
    return { host, name, password, port, tls, user };
  }
  const own = module.database.mode === "own" ? module.database : undefined;
  return {
    host: databaseService(databaseOwner(id, module) ?? id),
    name: own?.name ?? id,
    password: module.databasePassword,
    port: ENGINES[findModule(id).database.engine].port,
    tls: false,
    user: own?.user ?? id,
  };
};

export const contextFor = (
  state: State,
  id: string,
  commit: string
): ModuleContext => {
  const module = state.modules[id];
  if (!module) {
    throw new Error(`Module "${id}" is not in the state`);
  }
  const need = (values: Record<string, string>, kind: string, key: string) => {
    const value = values[key];
    if (value === undefined) {
      throw new Error(`Module "${id}" has no ${kind} "${key}"`);
    }
    return value;
  };
  return {
    commit,
    db: connection(id, module),
    input: (key) => module.inputs[key],
    module: (other) =>
      activeModules(state).some(([active]) => active === other)
        ? contextFor(state, other, commit)
        : undefined,
    redisHost: "redis",
    secret: (key) => need(module.secrets, "secret", key),
    url: (key) => need(module.addresses, "address", key),
    version: module.version,
  };
};

const ENV_HEADER = `# Managed by the BytePanel installer. Change these settings by running "bytepanel".
# Variables you add yourself are kept.
`;

/**
 * Builds an env file. Keys in `managed` are set or, when undefined, dropped.
 * Any other line in the existing file belongs to the user and is kept as it is.
 */
export const renderEnv = (
  managed: Record<string, string | undefined>,
  existing = ""
): string => {
  const lines = Object.entries(managed).flatMap(([key, value]) => {
    if (value === undefined) {
      return [];
    }
    if (/['\r\n\0]/u.test(value)) {
      throw new Error(`${key} has a character an env file can't hold`);
    }
    // Single quotes stop Docker Compose from expanding "$".
    return [`${key}='${value}'`];
  });
  const extra = existing.split(/\r?\n/u).filter((line) => {
    const key = /^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=/u.exec(line);
    return key?.[1] && !Object.hasOwn(managed, key[1]);
  });
  return `${ENV_HEADER}${[...lines, ...(extra.length > 0 ? ["", "# Added by you", ...extra] : [])].join("\n")}\n`;
};

/** Env files by name, each with the keys the installer manages. */
export const envFiles = (
  state: State,
  commit: string
): Record<string, Record<string, string | undefined>> => {
  const files: Record<string, Record<string, string | undefined>> = {};
  for (const [id] of activeModules(state)) {
    Object.assign(files, findModule(id).env(contextFor(state, id, commit)));
  }
  for (const owner of activeDatabases(state)) {
    const database = state.databases[owner];
    if (database) {
      files[databaseService(owner)] = ENGINES[database.engine].env(
        database.rootPassword
      );
    }
  }
  return files;
};

const LOGGING = {
  driver: "json-file",
  options: { "max-file": "3", "max-size": "10m" },
};

const health = (test: string[], startPeriod: string) => ({
  interval: "5s",
  retries: 12,
  start_period: startPeriod,
  test,
  timeout: "5s",
});

export const renderCompose = (state: State, commit: string): string => {
  const services: Record<string, unknown> = {};
  const volumes: Record<string, { name: string }> = {};
  const volume = (name: string) => {
    volumes[name] = { name: volumeName(name) };
    return name;
  };
  const healthy = { condition: "service_healthy" };

  for (const owner of activeDatabases(state)) {
    const database = state.databases[owner];
    if (!database) {
      throw new Error(`No database server is recorded for "${owner}"`);
    }
    const engine = ENGINES[database.engine];
    const name = databaseService(owner);
    services[name] = {
      env_file: `env/${name}.env`,
      healthcheck: health(engine.healthcheck, "60s"),
      image: engine.image,
      logging: LOGGING,
      restart: "unless-stopped",
      volumes: [`${volume(name)}:${engine.volume}`],
    };
  }

  services.redis = {
    command: ["redis-server", "--appendonly", "yes"],
    healthcheck: health(["CMD", "redis-cli", "ping"], "10s"),
    image: "redis:7-alpine",
    logging: LOGGING,
    restart: "unless-stopped",
    volumes: [`${volume("redis")}:/data`],
  };

  for (const [id, module] of activeModules(state)) {
    const def = findModule(id);
    const owner = databaseOwner(id, module);
    for (const [name, service] of Object.entries(
      def.services(contextFor(state, id, commit))
    )) {
      const ports =
        state.proxy.mode === "own"
          ? def.addresses
              .filter((a) => a.service === name)
              .map(
                (a) =>
                  `127.0.0.1:${module.ports[a.key] ?? a.localPort}:${a.servicePort}`
              )
          : [];
      services[name] = {
        build: {
          args: service.build.args,
          context: `./modules/${id}/${service.build.context}`,
        },
        command: service.command,
        depends_on: {
          redis: healthy,
          ...(owner ? { [databaseService(owner)]: healthy } : {}),
        },
        env_file: `env/${service.env}.env`,
        extra_hosts: ["host.docker.internal:host-gateway"],
        healthcheck:
          service.healthcheck && health(service.healthcheck, "120s"),
        image: `${PROJECT}/${name}:local`,
        logging: LOGGING,
        ports: ports.length > 0 ? ports : undefined,
        // Only ever built here, never downloaded.
        pull_policy: "never",
        restart: "unless-stopped",
        volumes: service.volumes?.map((mount) => {
          const [source = "", target = ""] = mount.split(":");
          return `${volume(source)}:${target}`;
        }),
      };
    }
  }

  if (state.proxy.mode === "builtin") {
    services.caddy = {
      image: "caddy:2-alpine",
      logging: LOGGING,
      ports: ["80:80", "443:443", "443:443/udp"],
      restart: "unless-stopped",
      volumes: [
        "./caddy:/etc/caddy:ro",
        `${volume("caddy-data")}:/data`,
        `${volume("caddy-config")}:/config`,
      ],
    };
  }

  // Dropping undefined values, which YAML has no way to write.
  const compose = JSON.parse(
    JSON.stringify({ name: PROJECT, services, volumes })
  );
  return `# Written by the BytePanel installer. Put your own changes in compose.override.yaml.\n${Bun.YAML.stringify(compose, null, 2)}\n`;
};

export const renderCaddyfile = (state: State): string => {
  const { email } = state.proxy;
  const blocks = activeModules(state).flatMap(([id, module]) =>
    findModule(id).addresses.map((address) => {
      const { host } = new URL(module.addresses[address.key] ?? "");
      return `${host} {\n\treverse_proxy ${address.service}:${address.servicePort}\n}\n`;
    })
  );
  return [email ? `{\n\temail ${email}\n}\n` : "", ...blocks]
    .filter(Boolean)
    .join("\n");
};
