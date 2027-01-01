FROM node:24-bookworm-slim AS build
RUN npm install -g bun@1.4.4
WORKDIR /app
COPY . .
# Releases for the web installer come already built, because building needs more
# memory than many servers have. From a git checkout this builds as usual.
RUN if [ -d prebuilt ]; then \
    node prebuilt/unpack-next.mjs .next; \
  else \
    bun install --frozen-lockfile && NEXT_TELEMETRY_DISABLED=1 NODE_OPTIONS=--max-old-space-size=2048 bun run build; \
  fi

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
