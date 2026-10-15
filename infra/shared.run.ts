// The one Railway project every site deploys into, and the Postgres server
// they share. Each site gets its own database and role on it (see
// postgres-database.ts), never the superuser.
//
//   pnpm deploy:shared    Railway project "apps": Postgres 18
//
// Deploy this before any site stack: they read its outputs via
// Output.stackRef("Shared", { stage: "prod" }) and add their services to
// this project, so they reach Postgres over Railway's private network.
//
// Postgres also keeps a public TCP proxy, for the laptop only: provisioning
// per-site databases and the publisher.

import * as Alchemy from "alchemy";
import * as Cloudflare from "alchemy/Cloudflare";
import * as Output from "alchemy/Output";
import * as Railway from "alchemy/Railway";
import * as RemovalPolicy from "alchemy/RemovalPolicy";
import { Stack } from "alchemy/Stack";
import * as Effect from "effect/Effect";

/** The shape site stacks read back with Output.stackRef. */
export interface SharedOutputs {
  /** The Railway project sites add their services to. */
  projectId: string;
  /** Its primary environment. */
  environmentId: string;
  /** `{name}.railway.internal`, reachable from services in this project. */
  postgresPrivateHost: string;
  /** Public TCP proxy host (`*.proxy.rlwy.net`), for the laptop. */
  postgresPublicHost: string;
  postgresPublicPort: number;
  /** Superuser URL, for provisioning per-site databases. Never give it to a service. */
  postgresAdminUrl: string;
}

export default Alchemy.Stack(
  "Shared",
  {
    providers: Railway.providers(),
    state: Cloudflare.state(),
  },
  Effect.gen(function* () {
    const stack = yield* Stack;
    if (stack.stage !== "prod") {
      yield* Effect.logWarning(
        `Stage "${stack.stage}" declares no resources. Use --stage prod.`,
      );
      return {};
    }

    // Retained: other stacks' services and data live here, so a destroy of
    // this stack must never take them with it.
    const project = yield* Railway.Project("Apps", { name: "apps" }).pipe(
      RemovalPolicy.retain(),
    );

    const postgres = yield* Railway.Postgres("Postgres", {
      project,
      name: "postgres",
      image: "ghcr.io/railwayapp-templates/postgres-ssl:18",
      public: true,
    }).pipe(RemovalPolicy.retain());

    return {
      projectId: project.projectId,
      environmentId: project.environmentId,
      postgresPrivateHost: Output.interpolate`${postgres.name}.railway.internal`,
      postgresPublicHost: postgres.tcpProxyDomain,
      postgresPublicPort: postgres.tcpProxyPort,
      postgresAdminUrl: postgres.publicConnectionUri,
    };
  }),
);
