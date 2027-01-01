import type { ModuleView } from "../api";
import { Choice, Field } from "./fields";
import type { Form, ModuleForm } from "./form";

const ENGINE_NAMES = { mariadb: "MariaDB", postgres: "PostgreSQL" };

export type ErrorFor = (path: string) => string | undefined;

interface Props {
  errorFor: ErrorFor;
  form: Form;
  module: ModuleView;
  modules: ModuleView[];
  onChange: (next: ModuleForm) => void;
  values: ModuleForm;
}

const DatabaseSettings = ({
  errorFor,
  form,
  module,
  modules,
  onChange,
  values,
}: Props) => {
  const { database } = values;
  const engine = ENGINE_NAMES[module.engine];
  const locked = module.saved?.setupDone ?? false;
  const set = (change: Partial<ModuleForm["database"]>) =>
    onChange({ ...values, database: { ...database, ...change } });
  const others = modules.filter(
    (m) => m.id !== module.id && form.modules[m.id]?.enabled
  );
  const partners = others.filter(
    (m) =>
      m.engine === module.engine &&
      form.modules[m.id]?.database.mode === "own"
  );
  const mismatched = others.filter((m) => m.engine !== module.engine);
  const name = `${module.id}-database`;

  return (
    <fieldset>
      <legend>Database</legend>
      <Choice
        checked={database.mode === "own"}
        disabled={locked && database.mode !== "own"}
        label="Its own database"
        name={name}
        onSelect={() => set({ mode: "own" })}
      >
        The installer runs a {engine} server just for {module.name}.
      </Choice>
      {database.mode === "own" && (
        <div className="grid nested">
          {(["name", "user", "password"] as const).map((key) => (
            <Field
              disabled={locked && key !== "password"}
              error={errorFor(`database.${key}`)}
              help={
                key === "password" && !locked
                  ? "Leave empty to generate a strong one."
                  : undefined
              }
              key={key}
              label={
                { name: "Database name", password: "Password", user: "Username" }[
                  key
                ]
              }
              onChange={(value) =>
                onChange({
                  ...values,
                  ownDatabase: { ...values.ownDatabase, [key]: value },
                })
              }
              placeholder={
                key === "password"
                  ? locked
                    ? "Saved. Leave empty to keep it."
                    : undefined
                  : module.id
              }
              type={key === "password" ? "password" : "text"}
              value={values.ownDatabase[key]}
            />
          ))}
        </div>
      )}
      {partners.map((partner) => (
        <Choice
          checked={database.mode === "shared" && database.with === partner.id}
          disabled={
            locked &&
            !(database.mode === "shared" && database.with === partner.id)
          }
          key={partner.id}
          label={`Same database server as ${partner.name}`}
          name={name}
          onSelect={() => set({ mode: "shared", with: partner.id })}
        >
          Uses less memory. {module.name} gets a separate database and login on
          it.
        </Choice>
      ))}
      {partners.length === 0 && mismatched.length > 0 && (
        <Choice
          checked={false}
          disabled
          label="Same database server"
          name={name}
          onSelect={() => {}}
        >
          Not possible with {mismatched.map((m) => m.name).join(" or ")}, which{" "}
          uses {ENGINE_NAMES[mismatched[0]?.engine ?? "postgres"]}.{" "}
          {module.name} needs {engine}.
        </Choice>
      )}
      <Choice
        checked={database.mode === "external"}
        disabled={locked && database.mode !== "external"}
        label={`A ${engine} database I already have`}
        name={name}
        onSelect={() => set({ mode: "external" })}
      >
        Use an empty database, or one {module.name} already uses.
      </Choice>
      {errorFor("database") && (
        <p className="note error">{errorFor("database")}</p>
      )}
      {locked && (
        <p className="note">
          {module.name} already has data here, so where it lives is fixed.
          Remove the module with its data to choose again.
        </p>
      )}
      {database.mode === "external" && (
        <div className="grid">
          <Field
            error={errorFor("database.host")}
            help="For a database on this server, use host.docker.internal."
            label="Host"
            onChange={(host) => set({ host })}
            placeholder="db.example.com"
            value={database.host}
          />
          <Field
            error={errorFor("database.port")}
            label="Port"
            onChange={(port) => set({ port })}
            type="number"
            value={database.port}
          />
          <Field
            error={errorFor("database.name")}
            label="Database name"
            onChange={(value) => set({ name: value })}
            value={database.name}
          />
          <Field
            error={errorFor("database.user")}
            label="Username"
            onChange={(user) => set({ user })}
            value={database.user}
          />
          <Field
            error={errorFor("database.password")}
            label="Password"
            onChange={(password) => set({ password })}
            placeholder={
              module.saved?.database.mode === "external"
                ? "Saved. Leave empty to keep it."
                : undefined
            }
            type="password"
            value={database.password}
          />
          {module.supportsTls ? (
            <label className="check">
              <input
                checked={database.tls}
                onChange={(event) => set({ tls: event.target.checked })}
                type="checkbox"
              />
              Require TLS (needs a valid certificate)
            </label>
          ) : (
            <p className="note">
              {module.name} connects without encryption, so use a private
              network.
            </p>
          )}
        </div>
      )}
    </fieldset>
  );
};

export const ModuleSettings = (props: Props) => {
  const { errorFor, form, module, onChange, values } = props;
  const groups = Map.groupBy(module.inputs, (input) => input.group);
  return (
    <section className="card">
      <h2>{module.name}</h2>
      <fieldset>
        <legend>Addresses</legend>
        {module.addresses.map((address) => (
          <div className="grid" key={address.key}>
            <Field
              error={errorFor(`addresses.${address.key}`)}
              help={address.help}
              label={address.label}
              onChange={(value) =>
                onChange({
                  ...values,
                  addresses: { ...values.addresses, [address.key]: value },
                })
              }
              placeholder={address.placeholder}
              value={values.addresses[address.key] ?? ""}
            />
            {form.proxy.mode === "own" && (
              <Field
                error={errorFor(`ports.${address.key}`)}
                help="Point your proxy at 127.0.0.1 on this port."
                label="Local port"
                onChange={(value) =>
                  onChange({
                    ...values,
                    ports: { ...values.ports, [address.key]: value },
                  })
                }
                type="number"
                value={values.ports[address.key] ?? ""}
              />
            )}
          </div>
        ))}
      </fieldset>

      {module.needsAdmin && !module.saved?.setupDone && (
        <fieldset>
          <legend>Admin account</legend>
          <div className="grid">
            {(["name", "email", "password"] as const).map((key) => (
              <Field
                error={errorFor(`admin.${key}`)}
                help={
                  key === "password" ? "At least 12 characters." : undefined
                }
                key={key}
                label={{ email: "Email", name: "Name", password: "Password" }[key]}
                onChange={(value) =>
                  onChange({
                    ...values,
                    admin: { ...values.admin, [key]: value },
                  })
                }
                type={key === "name" ? "text" : key}
                value={values.admin[key]}
              />
            ))}
          </div>
        </fieldset>
      )}

      <DatabaseSettings {...props} />

      {[...groups].map(([group, inputs]) => {
        const required = inputs.some((input) => input.required);
        const failed = inputs.some((i) => errorFor(`inputs.${i.key}`));
        const fields = (
          <div className="grid">
            {inputs.map((input) => {
              const isSaved =
                module.saved?.savedPasswords.includes(input.key) &&
                !values.cleared.includes(input.key);
              return (
                <Field
                  error={errorFor(`inputs.${input.key}`)}
                  help={input.help}
                  key={input.key}
                  label={input.label}
                  onChange={(value) =>
                    onChange({
                      ...values,
                      inputs: { ...values.inputs, [input.key]: value },
                    })
                  }
                  placeholder={
                    isSaved
                      ? "Saved. Leave empty to keep it."
                      : input.placeholder
                  }
                  type={input.type}
                  value={values.inputs[input.key] ?? ""}
                >
                  {isSaved && (
                    <button
                      className="quiet"
                      onClick={() =>
                        onChange({
                          ...values,
                          cleared: [...values.cleared, input.key],
                        })
                      }
                      type="button"
                    >
                      Clear
                    </button>
                  )}
                </Field>
              );
            })}
          </div>
        );
        return required ? (
          <fieldset key={group}>
            <legend>{group}</legend>
            {fields}
          </fieldset>
        ) : (
          <details key={group} open={failed || undefined}>
            <summary>
              {group} <span className="note">optional</span>
            </summary>
            {fields}
          </details>
        );
      })}
    </section>
  );
};
