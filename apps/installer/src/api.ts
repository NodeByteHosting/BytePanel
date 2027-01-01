import { timingSafeEqual } from "node:crypto";

import { MODULES } from "../modules";
import type {
  AddressDefinition,
  Engine,
  InputDefinition,
} from "../modules/types";
import { applyPlan } from "./apply";
import type { Source } from "./files";
import { Job } from "./job";
import { contextFor } from "./render";
import { planChanges, requestSchema, targetVersion } from "./request";
import type { Action, Problem, Versions } from "./request";
import { run as runCommand } from "./run";
import type { Run } from "./run";
import { loadState } from "./state";
import type { DatabaseChoice, ModuleState, Proxy } from "./state";

export interface SavedModule {
  addresses: Record<string, string>;
  database: DatabaseChoice;
  /** Password fields are left out; `savedPasswords` lists the ones that are set. */
  inputs: Record<string, string>;
  nextSteps: string[];
  ports: Record<string, number>;
  savedPasswords: string[];
  setupDone: boolean;
  status: ModuleState["status"];
  version: string;
}

export interface ModuleView {
  addresses: AddressDefinition[];
  description: string;
  engine: Engine;
  id: string;
  inputs: InputDefinition[];
  name: string;
  needsAdmin: boolean;
  saved?: SavedModule;
  supportsTls: boolean;
  version: string;
}

export interface Overview {
  job: boolean;
  modules: ModuleView[];
  proxy: Proxy;
}

export interface PlanView {
  actions: Action[];
  problems: Problem[];
}

export interface ApiOptions {
  commit: string;
  dir: string;
  onFinish: () => void;
  run?: Run;
  source: Source;
  token: string;
  versions: Versions;
}

const MAX_BODY = 256 * 1024;

const sameToken = (given: string, expected: string) => {
  const a = Buffer.from(given);
  const b = Buffer.from(expected);
  return a.length === b.length && timingSafeEqual(a, b);
};

const reply = (body: unknown, status = 200) =>
  Response.json(body, { headers: { "Cache-Control": "no-store" }, status });

export const createApi = (options: ApiOptions) => {
  const { commit, dir, onFinish, run = runCommand, source, token, versions } =
    options;
  let job: Job | undefined;

  const overview = async (): Promise<Overview> => {
    const state = await loadState(dir);
    return {
      job: job !== undefined,
      modules: MODULES.map((def) => {
        const module = state.modules[def.id];
        const passwords = def.inputs
          .filter((input) => input.type === "password")
          .map((input) => input.key);
        return {
          addresses: def.addresses,
          description: def.description,
          engine: def.database.engine,
          id: def.id,
          inputs: def.inputs,
          name: def.name,
          needsAdmin: Boolean(def.admin),
          saved: module && {
            addresses: module.addresses,
            database:
              module.database.mode === "external"
                ? { ...module.database, password: "" }
                : module.database,
            inputs: Object.fromEntries(
              Object.entries(module.inputs).filter(
                ([key]) => !passwords.includes(key)
              )
            ),
            nextSteps:
              module.status === "installed"
                ? def.nextSteps(contextFor(state, def.id, commit))
                : [],
            ports: module.ports,
            savedPasswords: passwords.filter((key) => module.inputs[key]),
            setupDone: module.setupDone,
            status: module.status,
            version: module.version,
          },
          supportsTls: def.database.supportsTls,
          version: targetVersion(def.id, module?.version, versions),
        };
      }),
      proxy: state.proxy,
    };
  };

  const change = async (request: Request, apply: boolean) => {
    const text = await request.text();
    if (text.length > MAX_BODY) {
      return reply({ error: "The request is too large." }, 413);
    }
    let body: unknown;
    try {
      body = JSON.parse(text);
    } catch {
      return reply({ error: "The request isn't valid JSON." }, 400);
    }
    const parsed = requestSchema.safeParse(body);
    if (!parsed.success) {
      const [issue] = parsed.error.issues;
      return reply(
        { error: `${issue?.path.join(".")}: ${issue?.message}` },
        400
      );
    }
    if (job?.running) {
      return reply({ error: "Another change is still running." }, 409);
    }
    const previous = await loadState(dir);
    const plan = planChanges(previous, parsed.data, versions);
    const view: PlanView = { actions: plan.actions, problems: plan.problems };
    if (!apply) {
      return reply(view);
    }
    if (plan.problems.length > 0 || plan.actions.length === 0) {
      return reply(view, 422);
    }
    // Checked again, because loading the state gave other requests a turn.
    if (job?.running) {
      return reply({ error: "Another change is still running." }, 409);
    }
    job = new Job((current) =>
      applyPlan(plan, {
        commit,
        dir,
        log: current.log,
        previous,
        run,
        source,
        step: current.step,
      })
    );
    return reply(view, 202);
  };

  return {
    handle: async (request: Request): Promise<Response> => {
      const given = request.headers.get("authorization") ?? "";
      if (!sameToken(given, `Bearer ${token}`)) {
        return reply(
          { error: "This link has expired. Use the one in your terminal." },
          401
        );
      }
      const url = new URL(request.url);
      try {
        switch (`${request.method} ${url.pathname}`) {
          case "GET /api/overview": {
            return reply(await overview());
          }
          case "POST /api/plan": {
            return await change(request, false);
          }
          case "POST /api/apply": {
            return await change(request, true);
          }
          case "GET /api/job": {
            const from = Number(url.searchParams.get("from")) || 0;
            return job
              ? reply(job.view(from))
              : reply({ error: "Nothing is running." }, 404);
          }
          case "POST /api/finish": {
            if (job?.running) {
              return reply({ error: "A change is still running." }, 409);
            }
            onFinish();
            return reply({ ok: true });
          }
          default: {
            return reply({ error: "Not found." }, 404);
          }
        }
      } catch (error) {
        console.error(error);
        return reply(
          { error: error instanceof Error ? error.message : String(error) },
          500
        );
      }
    },
    isBusy: () => job?.running ?? false,
  };
};
