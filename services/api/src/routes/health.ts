import type { FastifyPluginCallback } from "fastify";

/** Liveness probe: answers 200 while the process can serve requests. */
export const healthRoutes: FastifyPluginCallback = (app, _opts, done) => {
  app.get(
    "/health",
    {
      schema: {
        response: {
          200: {
            type: "object",
            properties: { status: { type: "string", const: "ok" } },
            required: ["status"],
          },
        },
      },
    },
    () => ({ status: "ok" }),
  );
  done();
};
