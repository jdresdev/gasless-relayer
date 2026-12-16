import Fastify, { type FastifyBaseLogger, type FastifyInstance } from "fastify";

import { healthRoutes } from "./routes/health.js";

export interface AppOptions {
  /** Logger shared with the rest of the process; logging is off when omitted. */
  logger?: FastifyBaseLogger;
}

/**
 * Builds the Fastify instance without binding a port, so tests can drive it
 * with `app.inject()` and the entrypoint owns the listen/close lifecycle.
 */
export function buildApp(options: AppOptions = {}): FastifyInstance {
  const app = options.logger
    ? Fastify({ loggerInstance: options.logger })
    : Fastify({ logger: false });

  app.register(healthRoutes);

  return app;
}
