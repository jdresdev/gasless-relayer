import { isAddress, type Address } from "viem";
import { z } from "zod";

import { ConfigError } from "./config.js";

const chainConfigSchema = z.object({
  /** JSON-RPC endpoint of the chain the forwarder is deployed on. */
  RPC_URL: z.url({ protocol: /^https?$/ }),
  CHAIN_ID: z.coerce.number().int().min(1),
  FORWARDER_ADDRESS: z
    .string()
    .refine(
      (value) => isAddress(value, { strict: false }),
      "must be a 0x-prefixed 20-byte address",
    )
    .transform((value) => value.toLowerCase() as Address),
  /** How long a quoted request stays valid, in seconds. */
  QUOTE_DEADLINE_SECONDS: z.coerce
    .number()
    .int()
    .min(30)
    .max(3_600)
    .default(600),
  /** Percentage added on top of the estimated gas, to absorb small differences at execution time. */
  QUOTE_GAS_BUFFER_PERCENT: z.coerce.number().int().min(0).max(100).default(20),
});

export type ChainConfig = z.infer<typeof chainConfigSchema>;

/**
 * Parses the settings the API needs to talk to the chain. They are separate
 * from `loadConfig` so only the entrypoint requires them. Throws a ConfigError
 * listing every invalid variable.
 */
export function loadChainConfig(
  env: NodeJS.ProcessEnv = process.env,
): ChainConfig {
  const result = chainConfigSchema.safeParse(env);
  if (!result.success) {
    throw new ConfigError(
      `Invalid chain configuration:\n${z.prettifyError(result.error)}`,
    );
  }
  return result.data;
}
