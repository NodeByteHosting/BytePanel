FROM node:24-bookworm-slim AS build
RUN npm install -g bun@1.4.4
WORKDIR /app
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile
COPY . .
RUN NEXT_TELEMETRY_DISABLED=1 bun run build

FROM node:24-bookworm-slim
ENV NODE_ENV=production
ENV PORT=3000
# Docker sets HOSTNAME to the container ID, and Next.js would listen on that.
ENV HOSTNAME=0.0.0.0
WORKDIR /app
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
