import type { FastifyPluginCallbackZod } from "fastify-type-provider-zod";
import { z } from "zod";

/**
 * Liveness probe: answers 200 while the process can serve requests. It is
 * exempt from rate limiting so orchestrator probes are never throttled.
 */
export const healthRoutes: FastifyPluginCallbackZod = (app, _opts, done) => {
  app.get(
    "/health",
    {
      config: { rateLimit: false },
      schema: { response: { 200: z.object({ status: z.literal("ok") }) } },
    },
    () => ({ status: "ok" as const }),
  );
  done();
};
