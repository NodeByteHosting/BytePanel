import type { Overview, PlanView } from "../api";
import type { JobView } from "../job";
import type { InstallRequest } from "../request";

const TOKEN_KEY = "bytepanel-installer-token";

/** Takes the token out of the address bar and keeps it for reloads of this tab. */
const readToken = () => {
  const given = window.location.hash.slice(1);
  if (given) {
    sessionStorage.setItem(TOKEN_KEY, given);
    window.history.replaceState(null, "", window.location.pathname);
  }
  return sessionStorage.getItem(TOKEN_KEY) ?? "";
};

const token = readToken();

const call = async <T>(path: string, body?: unknown): Promise<T> => {
  const res = await fetch(`/api/${path}`, {
    body: body === undefined ? undefined : JSON.stringify(body),
    headers: { Authorization: `Bearer ${token}` },
    method: body === undefined ? "GET" : "POST",
  });
  const data = (await res.json()) as T & { error?: string; problems?: unknown };
  // A plan with problems is an answer, not a failure.
  if (!res.ok && !data.problems) {
    throw new Error(data.error ?? `The installer answered ${res.status}`);
  }
  return data;
};

export const client = {
  apply: (request: InstallRequest) => call<PlanView>("apply", request),
  finish: () => call<{ ok: true }>("finish", {}),
  job: (from: number) => call<JobView>(`job?from=${from}`),
  overview: () => call<Overview>("overview"),
  plan: (request: InstallRequest) => call<PlanView>("plan", request),
};
