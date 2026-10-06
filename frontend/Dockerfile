# syntax=docker/dockerfile:1
# Build context is the repository root: the pnpm lockfile lives there.
#   docker build -f frontend/Dockerfile .
FROM node:24-alpine AS build
RUN corepack enable
WORKDIR /repo
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY frontend/package.json frontend/
RUN pnpm install --frozen-lockfile --filter anuragpradhan-web
COPY frontend/ frontend/
RUN pnpm --filter anuragpradhan-web build

# The server bundle is self-contained (see bundleServerDependencies in
# astro.config.mjs), so the runtime
# image is Node plus dist/ — no node_modules.
FROM node:24-alpine
ENV NODE_ENV=production HOST=:: PORT=4321
WORKDIR /app
COPY --from=build --chown=node:node /repo/frontend/dist ./dist
USER node
EXPOSE 4321
CMD ["node", "./dist/server/entry.mjs"]
