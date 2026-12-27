import type { ModuleView, Overview } from "../api";
import type { InstallRequest } from "../request";

/** What the user has typed. Everything is text until it is sent. */
export interface ModuleForm {
  addresses: Record<string, string>;
  admin: { email: string; name: string; password: string };
  /** Saved passwords the user asked to clear. */
  cleared: string[];
  database: {
    host: string;
    mode: "external" | "own" | "shared";
    name: string;
    password: string;
    port: string;
    tls: boolean;
    user: string;
    with: string;
  };
  /** For a database the installer runs. The module ID and a random password by default. */
  ownDatabase: { name: string; password: string; user: string };
  deleteData: boolean;
  enabled: boolean;
  inputs: Record<string, string>;
  ports: Record<string, string>;
}

export interface Form {
  modules: Record<string, ModuleForm>;
  proxy: { email: string; mode: "builtin" | "own" };
}

const defaultPort = (module: ModuleView) =>
  module.engine === "postgres" ? "5432" : "3306";

const moduleForm = (module: ModuleView): ModuleForm => {
  const { saved } = module;
  const database = saved?.database;
  const external = database?.mode === "external" ? database : undefined;
  return {
    addresses: Object.fromEntries(
      module.addresses.map((a) => [
        a.key,
        (saved?.addresses[a.key] ?? "").replace(/^https:\/\//u, ""),
      ])
    ),
    admin: { email: "", name: "", password: "" },
    cleared: [],
    database: {
      host: external?.host ?? "",
      mode: database?.mode ?? "own",
      name: external?.name ?? "",
      password: "",
      port: external ? String(external.port) : defaultPort(module),
      tls: external?.tls ?? false,
      user: external?.user ?? "",
      with: database?.mode === "shared" ? database.with : "",
    },
    ownDatabase: {
      name: (database?.mode === "own" && database.name) || module.id,
      password: "",
      user: (database?.mode === "own" && database.user) || module.id,
    },
    deleteData: false,
    enabled: saved ? saved.status !== "removed" : false,
    inputs: { ...saved?.inputs },
    ports: Object.fromEntries(
      module.addresses.map((a) => [
        a.key,
        String(saved?.ports[a.key] ?? a.localPort),
      ])
    ),
  };
};

export const createForm = (overview: Overview): Form => ({
  modules: Object.fromEntries(
    overview.modules.map((m) => [m.id, moduleForm(m)])
  ),
  proxy: {
    email: overview.proxy.email ?? "",
    mode: overview.proxy.mode,
  },
});

const databaseRequest = (
  form: ModuleForm,
  module: ModuleView
): InstallRequest["modules"][string]["database"] => {
  const { database } = form;
  if (database.mode === "own") {
    return { mode: "own", ...form.ownDatabase };
  }
  if (database.mode === "shared") {
    return { mode: "shared", with: database.with };
  }
  const hasSaved = module.saved?.database.mode === "external";
  return {
    host: database.host,
    mode: "external",
    name: database.name,
    password: database.password || (hasSaved ? null : ""),
    port: Number(database.port) || Number(defaultPort(module)),
    tls: database.tls,
    user: database.user,
  };
};

export const toRequest = (form: Form, overview: Overview): InstallRequest => ({
  modules: Object.fromEntries(
    overview.modules.map((module) => {
      const values = form.modules[module.id] ?? moduleForm(module);
      return [
        module.id,
        {
          addresses: values.addresses,
          admin:
            module.needsAdmin && !module.saved?.setupDone
              ? values.admin
              : undefined,
          database: databaseRequest(values, module),
          deleteData: !values.enabled && values.deleteData,
          enabled: values.enabled,
          inputs: Object.fromEntries(
            module.inputs.map((input) => {
              const value = values.inputs[input.key] ?? "";
              const keep =
                input.type === "password" &&
                !value &&
                !values.cleared.includes(input.key);
              return [input.key, keep ? null : value];
            })
          ),
          ports: Object.fromEntries(
            module.addresses.map((a) => [
              a.key,
              Number(values.ports[a.key]) || a.localPort,
            ])
          ),
        },
      ];
    })
  ),
  proxy: {
    email: form.proxy.email || undefined,
    mode: form.proxy.mode,
  },
});
