import { isAddress } from "viem";
import { z } from "zod";

const configSchema = z.object({
  /** Postgres connection string, shared with the API and relayer. */
  DATABASE_URL: z.url({ protocol: /^postgres(ql)?$/ }),
  /**
   * Postgres schema owned by Ponder, read by Ponder itself from this variable.
   * Required and never "public", which holds the API's tables (D1).
   */
  DATABASE_SCHEMA: z
    .string()
    .regex(/^[a-z_][a-z0-9_]*$/, "must be a lowercase SQL identifier")
    .refine((value) => value !== "public", 'must not be "public"'),
  /** JSON-RPC endpoint of the indexed chain. */
  RPC_URL: z.url({ protocol: /^(https?|wss?)$/ }),
  /** Chain to index. Sepolia by default. */
  CHAIN_ID: z.coerce.number().int().min(1).default(11_155_111),
  FORWARDER_ADDRESS: z
    .string()
    .refine(
      (value) => isAddress(value, { strict: false }),
      "must be a 0x-prefixed 20-byte address",
    )
    .transform((value) => value.toLowerCase() as `0x${string}`),
  /** Block at which the forwarder was deployed. */
  FORWARDER_START_BLOCK: z.coerce.number().int().min(0),
});

export type Config = z.infer<typeof configSchema>;

export class ConfigError extends Error {
  override readonly name = "ConfigError";
}

/**
 * Parses and validates the indexer configuration from environment variables.
 * Throws a ConfigError listing every invalid variable so startup fails fast.
 */
export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const result = configSchema.safeParse(env);
  if (!result.success) {
    throw new ConfigError(
      `Invalid environment configuration:\n${z.prettifyError(result.error)}`,
    );
  }
  return result.data;
}
