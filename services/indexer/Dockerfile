# syntax=docker/dockerfile:1
# Build context: the repository root (the pnpm workspace and its lockfile live there).

FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY services/indexer/package.json services/indexer/
RUN pnpm install --frozen-lockfile --filter @gasless/indexer

COPY services/indexer services/indexer
RUN pnpm --filter @gasless/indexer deploy --prod --legacy /out

# Ponder runs the TypeScript sources itself, so the image carries them as they are.
# It also writes generated files (ponder-env.d.ts, .ponder/) next to them at startup, so the
# unprivileged user owns the working directory.
FROM node:22-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=node:node /out ./
RUN chown node:node /app
USER node
EXPOSE 42069
CMD ["node_modules/.bin/ponder", "start"]