import { createPublicClient, http } from "viem";

import { buildApp } from "./app.js";
import { loadChainConfig } from "./chain-config.js";
import { ConfigError, loadConfig } from "./config.js";
import { createLogger } from "./logger.js";
import { createQuoteSource } from "./quote-source.js";

/** Upper bound for draining in-flight requests before forcing the exit. */
const SHUTDOWN_TIMEOUT_MS = 10_000;

/** How long a call to the chain node may take before the request fails. */
const RPC_TIMEOUT_MS = 10_000;

async function main(): Promise<void> {
  const config = loadConfig();
  const logger = createLogger(config.LOG_LEVEL);

  const chain = loadChainConfig();
  const client = createPublicClient({
    transport: http(chain.RPC_URL, { timeout: RPC_TIMEOUT_MS }),
  });
  // A node on another chain would hand out nonces and estimates for the wrong network.
  const nodeChainId = await client.getChainId();
  if (nodeChainId !== chain.CHAIN_ID) {
    throw new Error(
      `the node is on chain ${String(nodeChainId)} but CHAIN_ID is ${String(chain.CHAIN_ID)}`,
    );
  }

  const app = buildApp({
    logger,
    config,
    quote: {
      source: createQuoteSource(client, chain.FORWARDER_ADDRESS),
      chainId: chain.CHAIN_ID,
      forwarder: chain.FORWARDER_ADDRESS,
      deadlineSeconds: chain.QUOTE_DEADLINE_SECONDS,
      gasBufferPercent: chain.QUOTE_GAS_BUFFER_PERCENT,
    },
  });

  let shuttingDown = false;
  const shutdown = async (signal: NodeJS.Signals): Promise<void> => {
    if (shuttingDown) return;
    shuttingDown = true;
    logger.info({ signal }, "shutting down");

    // unref() keeps this timer from holding the event loop open on its own.
    setTimeout(() => {
      logger.error("graceful shutdown timed out, forcing exit");
      process.exit(1);
    }, SHUTDOWN_TIMEOUT_MS).unref();

    try {
      // Stops accepting connections and waits for in-flight requests.
      await app.close();
      logger.info("server closed");
    } catch (err) {
      logger.error({ err }, "error during shutdown");
      process.exitCode = 1;
    }
    // No process.exit() here: the process ends once the event loop is empty.
  };

  for (const signal of ["SIGINT", "SIGTERM"] as const) {
    process.once(signal, () => void shutdown(signal));
  }

  await app.listen({ host: config.HOST, port: config.PORT });
}

main().catch((err: unknown) => {
  if (err instanceof ConfigError) {
    console.error(err.message);
  } else {
    console.error("fatal startup error", err);
  }
  process.exit(1);
});
