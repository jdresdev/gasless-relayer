import type { FastifyError, FastifyReply, FastifyRequest } from "fastify";
import {
  hasZodFastifySchemaValidationErrors,
  isResponseSerializationError,
} from "fastify-type-provider-zod";

/** Body of every error response the API sends. */
export interface ErrorBody {
  error: {
    code: string;
    message: string;
    requestId: string;
    details?: { path: string; message: string }[];
  };
}

/**
 * An error a route raises on purpose, with the status and the machine-readable
 * code the caller sees. Its message is shown as is, so it must never carry
 * internals; put those in `cause`, which is logged for 5xx responses.
 */
export class ApiError extends Error {
  override readonly name = "ApiError";

  constructor(
    readonly statusCode: number,
    readonly code: string,
    message: string,
    options?: ErrorOptions,
  ) {
    super(message, options);
  }
}

const CODES: Record<number, string> = {
  400: "BAD_REQUEST",
  401: "UNAUTHORIZED",
  403: "FORBIDDEN",
  404: "NOT_FOUND",
  413: "PAYLOAD_TOO_LARGE",
  415: "UNSUPPORTED_MEDIA_TYPE",
  429: "RATE_LIMITED",
};

function send(
  reply: FastifyReply,
  status: number,
  body: Omit<ErrorBody["error"], "requestId">,
): FastifyReply {
  const payload: ErrorBody = {
    error: { ...body, requestId: reply.request.id },
  };
  return reply.status(status).send(payload);
}

/**
 * Turns any error into the uniform error body. Client errors keep their
 * message; server errors are logged in full and answered with a generic one
 * so internals never reach the caller.
 */
export function errorHandler(
  error: FastifyError,
  request: FastifyRequest,
  reply: FastifyReply,
): FastifyReply {
  if (error instanceof ApiError) {
    if (error.statusCode >= 500) {
      request.log.error({ err: error }, "request failed");
    }
    return send(reply, error.statusCode, {
      code: error.code,
      message: error.message,
    });
  }

  if (hasZodFastifySchemaValidationErrors(error)) {
    return send(reply, 400, {
      code: "VALIDATION_ERROR",
      message: "Request validation failed",
      details: error.validation.map((issue) => ({
        path: issue.instancePath,
        message: issue.message ?? "invalid value",
      })),
    });
  }

  const status = error.statusCode ?? 500;
  if (isResponseSerializationError(error) || status < 400 || status >= 500) {
    request.log.error({ err: error }, "request failed");
    return send(reply, 500, {
      code: "INTERNAL_ERROR",
      message: "Internal server error",
    });
  }

  return send(reply, status, {
    code: CODES[status] ?? "BAD_REQUEST",
    message: error.message,
  });
}

/** Answers unmatched routes with the uniform error body. */
export function notFoundHandler(
  request: FastifyRequest,
  reply: FastifyReply,
): FastifyReply {
  return send(reply, 404, {
    code: "NOT_FOUND",
    message: `Route ${request.method} ${request.url} not found`,
  });
}
