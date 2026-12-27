import type { Engine } from "../modules/types";

/** Every value here is a module ID or generated hex, but check before quoting. */
const safe = (value: string) => {
  if (!/^[a-z0-9]+$/u.test(value)) {
    throw new Error("Unexpected character in a database name or password");
  }
  return value;
};

/** Reads SQL on stdin, inside the database server's container. */
export const sqlClient = (engine: Engine): string[] =>
  engine === "postgres"
    ? ["psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1", "-q"]
    : ["sh", "-c", 'MYSQL_PWD="$MARIADB_ROOT_PASSWORD" exec mariadb -uroot'];

/** Creates a module's user and database, or updates the password. Repeatable. */
export const createDatabaseSql = (
  engine: Engine,
  rawName: string,
  rawPassword: string
): string => {
  const name = safe(rawName);
  const password = safe(rawPassword);
  if (engine === "postgres") {
    return `SELECT 'CREATE ROLE "${name}" LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '${name}') \\gexec
ALTER ROLE "${name}" WITH LOGIN PASSWORD '${password}';
SELECT 'CREATE DATABASE "${name}" OWNER "${name}"' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '${name}') \\gexec
REVOKE CONNECT ON DATABASE "${name}" FROM PUBLIC;
`;
  }
  return `CREATE DATABASE IF NOT EXISTS \`${name}\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '${name}'@'%' IDENTIFIED BY '${password}';
ALTER USER '${name}'@'%' IDENTIFIED BY '${password}';
GRANT ALL PRIVILEGES ON \`${name}\`.* TO '${name}'@'%';
`;
};

export const dropDatabaseSql = (engine: Engine, rawName: string): string => {
  const name = safe(rawName);
  return engine === "postgres"
    ? `DROP DATABASE IF EXISTS "${name}" WITH (FORCE);\nDROP ROLE IF EXISTS "${name}";\n`
    : `DROP DATABASE IF EXISTS \`${name}\`;\nDROP USER IF EXISTS '${name}'@'%';\n`;
};
