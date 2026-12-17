# syntax=docker/dockerfile:1
# Build context: the repository root (the pnpm workspace and its lockfile live there).

FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo

# Manifests first, so the install layer is reused until a dependency changes.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY services/api/package.json services/api/
RUN pnpm install --frozen-lockfile --filter @gasless/api

COPY services/api services/api
RUN pnpm --filter @gasless/api build \
 && pnpm --filter @gasless/api deploy --prod --legacy /out

FROM node:22-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build /out/package.json ./
COPY --from=build /out/node_modules ./node_modules
COPY --from=build /out/dist ./dist
USER node
EXPOSE 3000
CMD ["node", "dist/server.js"]