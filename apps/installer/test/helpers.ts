import type { InstallRequest, ModuleRequest } from "../src/request";

export const VERSION = "1.2.0";
export const VERSIONS = { bytepay: "0.3.0", gamepanel: VERSION };

export const gamepanelRequest = (
  change: Partial<ModuleRequest> = {}
): ModuleRequest => ({
  addresses: { web: "panel.example.com" },
  database: { mode: "own" },
  deleteData: false,
  enabled: true,
  inputs: {},
  ports: {},
  ...change,
});

export const bytepayRequest = (
  change: Partial<ModuleRequest> = {}
): ModuleRequest => ({
  addresses: { api: "api.example.com", web: "billing.example.com" },
  admin: {
    email: "ada@example.com",
    name: "Ada King Lovelace",
    password: "correct horse battery",
  },
  database: { mode: "own" },
  deleteData: false,
  enabled: true,
  inputs: { companyName: "Example Hosting" },
  ports: {},
  ...change,
});

export const requestFor = (
  modules: InstallRequest["modules"],
  mode: InstallRequest["proxy"]["mode"] = "builtin"
): InstallRequest => ({ modules, proxy: { mode } });
