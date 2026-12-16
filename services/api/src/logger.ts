import { pino, type DestinationStream, type Logger } from "pino";

/** Log paths whose values are replaced before they reach any log line. */
export const REDACTED_PATHS = [
  "*.headers.authorization",
  "*.headers.cookie",
  'res.headers["set-cookie"]',
];

/** Creates the process logger with credentials redacted. */
export function createLogger(
  level: string,
  destination?: DestinationStream,
): Logger {
  return pino(
    { level, redact: { paths: REDACTED_PATHS, censor: "[redacted]" } },
    destination,
  );
}
