import type { DatabaseConnection, Engine } from "../modules/types";

type Login = Pick<DatabaseConnection, "name" | "password" | "user">;

/** Requests are validated already, but these go into SQL as identifiers. */
const identifier = (value: string) => {
  if (!/^[a-z][a-z0-9_]*$/u.test(value)) {
    throw new Error("Unexpected character in a database or user name");
  }
  return value;
};

/** A quoted string. MariaDB also treats backslashes in strings as escapes. */
const literal = (engine: Engine, value: string) => {
  if (!/^[\x20-\x7E]+$/u.test(value)) {
    throw new Error("Unexpected character in a database password");
  }
  const escaped = engine === "mariadb" ? value.replaceAll("\\", "\\\\") : value;
  return `'${escaped.replaceAll("'", "''")}'`;
};

/** Reads SQL on stdin, inside the database server's container. */
export const sqlClient = (engine: Engine): string[] =>
  engine === "postgres"
    ? ["psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1", "-q"]
    : ["sh", "-c", 'MYSQL_PWD="$MARIADB_ROOT_PASSWORD" exec mariadb -uroot'];

/** Creates a module's user and database, or updates the password. Repeatable. */
export const createDatabaseSql = (engine: Engine, login: Login): string => {
  const name = identifier(login.name);
  const user = identifier(login.user);
  const password = literal(engine, login.password);
  if (engine === "postgres") {
    return `SELECT 'CREATE ROLE "${user}" LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '${user}') \\gexec
ALTER ROLE "${user}" WITH LOGIN PASSWORD ${password};
SELECT 'CREATE DATABASE "${name}" OWNER "${user}"' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '${name}') \\gexec
ALTER DATABASE "${name}" OWNER TO "${user}";
REVOKE CONNECT ON DATABASE "${name}" FROM PUBLIC;
`;
  }
  // An unescaped "_" in a GRANT matches any character, so other databases too.
  const pattern = name.replaceAll("_", "\\_");
  return `CREATE DATABASE IF NOT EXISTS \`${name}\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '${user}'@'%' IDENTIFIED BY ${password};
ALTER USER '${user}'@'%' IDENTIFIED BY ${password};
GRANT ALL PRIVILEGES ON \`${pattern}\`.* TO '${user}'@'%';
`;
};

export const dropDatabaseSql = (
  engine: Engine,
  login: Pick<Login, "name" | "user">
): string => {
  const name = identifier(login.name);
  const user = identifier(login.user);
  return engine === "postgres"
    ? `DROP DATABASE IF EXISTS "${name}" WITH (FORCE);\nDROP ROLE IF EXISTS "${user}";\n`
    : `DROP DATABASE IF EXISTS \`${name}\`;\nDROP USER IF EXISTS '${user}'@'%';\n`;
};
