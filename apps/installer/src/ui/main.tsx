import { useCallback, useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";

import { Logo } from "../../../web/components/logo";
import type { ModuleView, Overview, PlanView } from "../api";
import type { JobView } from "../job";
import { client } from "./client";
import { Choice, Field } from "./fields";
import { createForm, toRequest } from "./form";
import type { Form, ModuleForm } from "./form";
import { ModuleSettings } from "./module-settings";

type Screen = "choose" | "configure" | "finished" | "progress" | "review";

const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error);

const statusText = (module: ModuleView, version: string) => {
  const { saved } = module;
  if (!saved) {
    return "Not installed";
  }
  if (saved.status === "removed") {
    return "Removed, data kept";
  }
  if (saved.status === "pending") {
    return "Last change didn't finish";
  }
  return saved.version === version
    ? `Installed, ${saved.version}`
    : `Installed, ${saved.version} (update to ${version})`;
};

const ChooseScreen = ({
  form,
  onChange,
  onNext,
  overview,
}: {
  form: Form;
  onChange: (id: string, change: Partial<ModuleForm>) => void;
  onNext: () => void;
  overview: Overview;
}) => {
  const [confirmations, setConfirmations] = useState<Record<string, string>>(
    {},
  );
  const allOn = overview.modules.every((m) => form.modules[m.id]?.enabled);
  const unconfirmed = overview.modules.some((m) => {
    const values = form.modules[m.id];
    return (
      values &&
      !values.enabled &&
      values.deleteData &&
      confirmations[m.id] !== m.name
    );
  });
  const nothing = overview.modules.every(
    (m) => !form.modules[m.id]?.enabled && !m.saved,
  );
  return (
    <>
      <h1>Choose your modules</h1>
      <p className="lead">
        Only the files for the modules you pick are downloaded. Run{" "}
        <code>bytepanel</code> on this server whenever you want to add, change
        or remove one.
      </p>
      <div className="modules">
        {overview.modules.map((module) => {
          const values = form.modules[module.id];
          if (!values) {
            return null;
          }
          return (
            <div
              className={values.enabled ? "card module on" : "card module"}
              key={module.id}
            >
              <label>
                <input
                  checked={values.enabled}
                  onChange={(event) =>
                    onChange(module.id, {
                      deleteData: false,
                      enabled: event.target.checked,
                    })
                  }
                  type="checkbox"
                />
                <span>
                  <strong>{module.name}</strong>
                  <span className="status">
                    {statusText(module, overview.version)}
                  </span>
                  <span className="note">{module.description}</span>
                </span>
              </label>
              {module.saved && !values.enabled && (
                <fieldset>
                  <legend>What should happen to its data?</legend>
                  <Choice
                    checked={!values.deleteData}
                    label="Keep it"
                    name={`${module.id}-data`}
                    onSelect={() => onChange(module.id, { deleteData: false })}
                  >
                    You can bring {module.name} back later as it was.
                  </Choice>
                  <Choice
                    checked={values.deleteData}
                    label="Delete it permanently"
                    name={`${module.id}-data`}
                    onSelect={() => onChange(module.id, { deleteData: true })}
                  >
                    {module.saved.database.mode === "external"
                      ? "Deletes uploaded files and saved settings. Your own database server is left alone."
                      : "Deletes its database, uploaded files and saved settings. This can't be undone."}
                  </Choice>
                  {values.deleteData && (
                    <Field
                      label={`Type ${module.name} to confirm`}
                      onChange={(value) =>
                        setConfirmations({
                          ...confirmations,
                          [module.id]: value,
                        })
                      }
                      value={confirmations[module.id] ?? ""}
                    />
                  )}
                </fieldset>
              )}
            </div>
          );
        })}
      </div>
      <div className="actions">
        <button
          className="secondary"
          disabled={allOn}
          onClick={() => {
            for (const module of overview.modules) {
              onChange(module.id, { deleteData: false, enabled: true });
            }
          }}
          type="button"
        >
          Select all
        </button>
        <button
          disabled={unconfirmed || nothing}
          onClick={onNext}
          type="button"
        >
          Continue
        </button>
      </div>
    </>
  );
};

const ProgressScreen = ({
  job,
  onRetry,
  onSettled,
}: {
  job: JobView | undefined;
  onRetry: () => void;
  onSettled: () => void;
}) => {
  const log = useRef<HTMLPreElement>(null);
  const lines = job?.lines ?? [];
  useEffect(() => {
    log.current?.scrollTo({ top: log.current.scrollHeight });
  }, [lines.length]);
  const failed = job?.status === "failed";
  return (
    <>
      <h1>
        {failed
          ? "That didn't work"
          : job?.status === "done"
            ? "All done"
            : "Working on it"}
      </h1>
      <p aria-live="polite" className={failed ? "banner error" : "lead"}>
        {failed
          ? `${job.step}: ${job.error}`
          : `${job?.step ?? "Starting"}${job?.status === "done" ? "." : "…"}`}
      </p>
      {!failed && job?.status !== "done" && (
        <p className="note">
          You can close this page. The work carries on while the installer is
          running in your terminal.
        </p>
      )}
      <pre className="log" ref={log}>
        {lines.join("\n")}
      </pre>
      <div className="actions">
        {failed && (
          <button onClick={onRetry} type="button">
            Back to settings
          </button>
        )}
        {job?.status === "done" && (
          <button onClick={onSettled} type="button">
            Continue
          </button>
        )}
      </div>
    </>
  );
};

const FinishedScreen = ({
  onChangeMore,
  overview,
}: {
  onChangeMore: () => void;
  overview: Overview;
}) => {
  const [closed, setClosed] = useState(false);
  const installed = overview.modules.filter(
    (m) => m.saved?.status === "installed",
  );
  return (
    <>
      <h1>
        {installed.length > 0 ? "What to do next" : "Nothing is installed"}
      </h1>
      {installed.map((module) => (
        <section className="card" key={module.id}>
          <h2>{module.name}</h2>
          <ol>
            {module.saved?.nextSteps.map((step) => (
              <li key={step}>{step}</li>
            ))}
          </ol>
        </section>
      ))}
      {closed ? (
        <p className="lead">
          The installer has closed. You can leave this page.
        </p>
      ) : (
        <div className="actions">
          <button className="secondary" onClick={onChangeMore} type="button">
            Change modules
          </button>
          <button
            onClick={async () => {
              await client.finish();
              setClosed(true);
            }}
            type="button"
          >
            Close the installer
          </button>
        </div>
      )}
    </>
  );
};

const App = () => {
  const [overview, setOverview] = useState<Overview>();
  const [form, setForm] = useState<Form>();
  const [screen, setScreen] = useState<Screen>("choose");
  const [plan, setPlan] = useState<PlanView>();
  const [job, setJob] = useState<JobView>();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const next = await client.overview();
    setOverview(next);
    setForm(createForm(next));
    return next;
  }, []);

  useEffect(() => {
    const start = async () => {
      try {
        const next = await load();
        if (next.job) {
          const current = await client.job(0);
          setJob(current);
          if (current.status === "running") {
            setScreen("progress");
          }
        }
      } catch (error_) {
        setError(message(error_));
      }
    };
    void start();
  }, [load]);

  const watching = screen === "progress" && job?.status === "running";
  const position = job?.next ?? 0;
  useEffect(() => {
    if (!watching) {
      return;
    }
    let stopped = false;
    let from = position;
    const poll = async () => {
      while (!stopped) {
        try {
          const update = await client.job(from);
          if (stopped) {
            return;
          }
          from = update.next;
          setError(undefined);
          setJob((old) => ({
            ...update,
            lines: [...(old?.lines ?? []), ...update.lines],
          }));
        } catch (error_) {
          setError(`Lost contact with the installer: ${message(error_)}`);
        }
        await new Promise((resolve) => {
          setTimeout(resolve, 1000);
        });
      }
    };
    void poll();
    return () => {
      stopped = true;
    };
    // Polling keeps its own position; restarting on each update would double up.
    // oxlint-disable-next-line react/exhaustive-deps
  }, [watching]);

  if (!overview || !form) {
    return error ? (
      <p className="banner error">{error}</p>
    ) : (
      <p className="lead">Loading…</p>
    );
  }

  const changeModule = (id: string, change: Partial<ModuleForm>) => {
    setPlan(undefined);
    setForm((old) => {
      const current = old?.modules[id];
      return old && current
        ? {
            ...old,
            modules: { ...old.modules, [id]: { ...current, ...change } },
          }
        : old;
    });
  };
  const problem = (path: string) =>
    plan?.problems.find((p) => p.path === path)?.message;
  const enabled = overview.modules.filter((m) => form.modules[m.id]?.enabled);

  const attempt = async (work: () => Promise<void>) => {
    setBusy(true);
    setError(undefined);
    try {
      await work();
    } catch (error_) {
      setError(message(error_));
    } finally {
      setBusy(false);
    }
  };

  const review = () =>
    attempt(async () => {
      const next = await client.plan(toRequest(form, overview));
      setPlan(next);
      setScreen(next.problems.length > 0 ? "configure" : "review");
    });

  const install = () =>
    attempt(async () => {
      const next = await client.apply(toRequest(form, overview));
      setPlan(next);
      if (next.problems.length > 0) {
        setScreen("configure");
        return;
      }
      setJob({ lines: [], next: 0, status: "running", step: "Starting" });
      setScreen("progress");
    });

  return (
    <>
      {error && <p className="banner error">{error}</p>}

      {screen === "choose" && (
        <ChooseScreen
          form={form}
          onChange={changeModule}
          onNext={() =>
            enabled.length > 0 ? setScreen("configure") : review()
          }
          overview={overview}
        />
      )}

      {screen === "configure" && (
        <>
          <h1>Settings</h1>
          {plan && plan.problems.length > 0 && (
            <p className="banner error">
              {plan.problems.length === 1
                ? "One setting needs"
                : `${plan.problems.length} settings need`}{" "}
              your attention.
            </p>
          )}
          <section className="card">
            <h2>HTTPS</h2>
            <Choice
              checked={form.proxy.mode === "builtin"}
              label="Set it up for me"
              name="proxy"
              onSelect={() =>
                setForm({ ...form, proxy: { ...form.proxy, mode: "builtin" } })
              }
            >
              Gets free certificates and renews them. Ports 80 and 443 must be
              free, and your domains must already point at this server.
            </Choice>
            <Choice
              checked={form.proxy.mode === "own"}
              label="I have my own reverse proxy"
              name="proxy"
              onSelect={() =>
                setForm({ ...form, proxy: { ...form.proxy, mode: "own" } })
              }
            >
              Modules only listen on 127.0.0.1, on ports you choose.
            </Choice>
            {form.proxy.mode === "builtin" && (
              <Field
                error={problem("proxy.email")}
                help="Optional. For notices about your certificates."
                label="Email"
                onChange={(email) =>
                  setForm({ ...form, proxy: { ...form.proxy, email } })
                }
                type="email"
                value={form.proxy.email}
              />
            )}
          </section>
          {enabled.map((module) => {
            const values = form.modules[module.id];
            return (
              values && (
                <ModuleSettings
                  errorFor={(path) => problem(`${module.id}.${path}`)}
                  form={form}
                  key={module.id}
                  module={module}
                  modules={overview.modules}
                  onChange={(next) => changeModule(module.id, next)}
                  values={values}
                />
              )
            );
          })}
          <div className="actions">
            <button
              className="secondary"
              onClick={() => setScreen("choose")}
              type="button"
            >
              Back
            </button>
            <button disabled={busy} onClick={review} type="button">
              Review
            </button>
          </div>
        </>
      )}

      {screen === "review" && plan && (
        <>
          <h1>Review</h1>
          {plan.actions.length === 0 ? (
            <p className="lead">There is nothing to change.</p>
          ) : (
            <section className="card">
              <ul className="plan">
                {plan.actions.map((action) => (
                  <li
                    className={action.kind === "delete" ? "danger" : undefined}
                    key={`${action.module}-${action.kind}`}
                  >
                    {action.text}
                  </li>
                ))}
              </ul>
              {plan.actions.some((a) => a.kind === "update") && (
                <p className="note">
                  Updates can change a module's database. Take a backup first.
                </p>
              )}
            </section>
          )}
          <div className="actions">
            <button
              className="secondary"
              onClick={() =>
                setScreen(enabled.length > 0 ? "configure" : "choose")
              }
              type="button"
            >
              Back
            </button>
            {plan.actions.length > 0 && (
              <button disabled={busy} onClick={install} type="button">
                Apply changes
              </button>
            )}
          </div>
        </>
      )}

      {screen === "progress" && (
        <ProgressScreen
          job={job}
          onRetry={() =>
            attempt(async () => {
              // Keeps what was typed, but learns what the failed run got done.
              setOverview(await client.overview());
              setPlan(undefined);
              setScreen("choose");
            })
          }
          onSettled={() =>
            attempt(async () => {
              await load();
              setPlan(undefined);
              setScreen("finished");
            })
          }
        />
      )}

      {screen === "finished" && (
        <FinishedScreen
          onChangeMore={() => setScreen("choose")}
          overview={overview}
        />
      )}
    </>
  );
};

const root = document.querySelector("#root");
if (root) {
  createRoot(root).render(
    <>
      <header>
        <Logo aria-hidden="true" className="logo" />
        <span>BytePanel installer</span>
      </header>
      <main>
        <App />
      </main>
    </>,
  );
}
