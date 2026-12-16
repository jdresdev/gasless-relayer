import { createConfig } from "ponder";

import { forwarderAbi } from "./src/abis/forwarder.js";
import { loadConfig } from "./src/env.js";

const env = loadConfig();

export default createConfig({
  database: {
    kind: "postgres",
    connectionString: env.DATABASE_URL,
  },
  chains: {
    main: { id: env.CHAIN_ID, rpc: env.RPC_URL },
  },
  contracts: {
    Forwarder: {
      abi: forwarderAbi,
      chain: "main",
      address: env.FORWARDER_ADDRESS,
      startBlock: env.FORWARDER_START_BLOCK,
    },
  },
});
