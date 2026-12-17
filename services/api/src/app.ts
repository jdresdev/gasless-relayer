import { randomUUID } from "node:crypto";

import cors from "@fastify/cors";
import helmet from "@fastify/helmet";
import rateLimit from "@fastify/rate-limit";
import Fastify, { type FastifyBaseLogger, type FastifyInstance } from "fastify";
import {
  serializerCompiler,
  validatorCompiler,
  type ZodTypeProvider,
} from "fastify-type-provider-zod";

import { loadConfig, type Config } from "./config.js";
import { errorHandler, notFoundHandler } from "./errors.js";
import { healthRoutes } from "./routes/health.js";
import { quoteRoutes, type QuoteRouteOptions } from "./routes/quote.js";

/** Settings that shape how the HTTP server behaves. */
export type AppConfig = Pick<
  Config,
  | "CORS_ORIGINS"
  | "BODY_LIMIT_BYTES"
  | "RATE_LIMIT_MAX"
  | "RATE_LIMIT_WINDOW_MS"
  | "TRUST_PROXY"
>;

export interface AppOptions {
  /** Logger shared with the rest of the process; logging is off when omitted. */
  logger?: FastifyBaseLogger;
  /** Server settings; the defaults of `loadConfig` apply when omitted. */
  config?: AppConfig;
  /** Chain access for `GET /quote`; the route is not registered when omitted. */
  quote?: QuoteRouteOptions;
}

/** Caller-supplied request ids are kept only when they are short and plain. */
const REQUEST_ID_PATTERN = /^[\w.-]{1,64}$/;

/**
 * Builds the Fastify instance without binding a port, so tests can drive it
 * with `app.inject()` and the entrypoint owns the listen/close lifecycle.
 */
export function buildApp(options: AppOptions = {}): FastifyInstance {
  const config = options.config ?? loadConfig({});

  const serverOptions = {
    bodyLimit: config.BODY_LIMIT_BYTES,
    trustProxy: config.TRUST_PROXY,
    requestIdHeader: false,
    genReqId: (req: { headers: Record<string, unknown> }): string => {
      const supplied = req.headers["x-request-id"];
      return typeof supplied === "string" && REQUEST_ID_PATTERN.test(supplied)
        ? supplied
        : randomUUID();
    },
  } as const;

  const app = (
    options.logger
      ? Fastify({ ...serverOptions, loggerInstance: options.logger })
      : Fastify({ ...serverOptions, logger: false })
  ).withTypeProvider<ZodTypeProvider>();

  app.setValidatorCompiler(validatorCompiler);
  app.setSerializerCompiler(serializerCompiler);
  app.setErrorHandler(errorHandler);

  app.addHook("onRequest", (request, reply, done) => {
    void reply.header("x-request-id", request.id);
    done();
  });

  app.register(helmet);
  app.register(cors, {
    origin: config.CORS_ORIGINS.length > 0 ? config.CORS_ORIGINS : false,
  });
  app.register(rateLimit, {
    max: config.RATE_LIMIT_MAX,
    timeWindow: config.RATE_LIMIT_WINDOW_MS,
  });
  // pp.rateLimit is decorated once the plugin above has loaded.
  app.after(() => {
    app.setNotFoundHandler({ preHandler: app.rateLimit() }, notFoundHandler);
  });

  app.register(healthRoutes);
  if (options.quote) {
    app.register(quoteRoutes, options.quote);
  }

  return app;
}
