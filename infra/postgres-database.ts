// A database and login role of their own on the shared Postgres server
// (shared.run.ts). Each site owns its database and can't connect to anyone
// else's. Safe to run repeatedly: it creates what's missing and resets the
// role's password to the one given.

import * as Alchemy from "alchemy";
import * as Effect from "effect/Effect";
import * as Redacted from "effect/Redacted";
import pg from "pg";

export interface PostgresDatabaseInput {
  /** Superuser URL of the shared server (SharedOutputs.postgresAdminUrl). */
  adminUrl: string;
  privateHost: string;
  publicHost: string;
  publicPort: number;
  /** Used for both the database and the role. Lowercase letters, digits, underscores. */
  name: string;
  password: Redacted.Redacted<string>;
}

export const PostgresDatabase = Alchemy.Action(
  "PostgresDatabase",
  Effect.fn(function* (input: PostgresDatabaseInput) {
    if (!/^[a-z_][a-z0-9_]*$/.test(input.name)) {
      return yield* Effect.die(new Error(`invalid database name: ${input.name}`));
    }
    const password = Redacted.value(input.password);

    yield* Effect.tryPromise(async () => {
      const client = new pg.Client({ connectionString: input.adminUrl });
      await client.connect();
      try {
        const name = client.escapeIdentifier(input.name);
        const secret = client.escapeLiteral(password);

        const role = await client.query("SELECT 1 FROM pg_roles WHERE rolname = $1", [input.name]);
        await client.query(
          role.rowCount
            ? `ALTER ROLE ${name} WITH LOGIN PASSWORD ${secret}`
            : `CREATE ROLE ${name} WITH LOGIN PASSWORD ${secret}`,
        );

        const db = await client.query("SELECT 1 FROM pg_database WHERE datname = $1", [input.name]);
        if (!db.rowCount) {
          // Owning the database makes the role the owner of its public schema
          // (pg_database_owner), so migrations can create tables.
          await client.query(`CREATE DATABASE ${name} OWNER ${name}`);
        }
        // Every role may connect to every database by default.
        await client.query(`REVOKE ALL ON DATABASE ${name} FROM PUBLIC`);
        await client.query(`GRANT ALL ON DATABASE ${name} TO ${name}`);
      } finally {
        await client.end();
      }
    });

    const user = encodeURIComponent(input.name);
    const pass = encodeURIComponent(password);
    const url = (hostPort: string, sslmode: string) =>
      `postgres://${user}:${pass}@${hostPort}/${user}?sslmode=${sslmode}`;
    return {
      // For services in the shared project. Railway's private network is
      // already encrypted (WireGuard) and never leaves the project.
      privateUrl: url(`${input.privateHost}:5432`, "disable"),
      // For the laptop. Railway's Postgres serves a self-signed certificate,
      // so this is encrypted but not verified; pgx's sslmode=require means
      // exactly that.
      publicUrl: url(`${input.publicHost}:${input.publicPort}`, "require"),
    };
  }),
);
