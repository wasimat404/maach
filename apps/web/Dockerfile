# The web app.
#
#   docker build -f apps/web/Dockerfile -t maach-web \
#     --build-arg NEXT_PUBLIC_API_URL=https://api.example.com \
#     --build-arg NEXT_PUBLIC_MEDIA_ORIGIN=https://media-bucket.s3.ap-south-1.amazonaws.com \
#     --build-arg NEXT_PUBLIC_DOCUMENTS_ORIGIN=https://kyc-bucket.s3.ap-south-1.amazonaws.com .
#
# The three addresses are compiled into the pages and into the content
# security policy, so an image belongs to the environment it was built for.
# A staging image must not be promoted to production; build again.

FROM docker.io/library/node:22-bookworm-slim AS build
ENV NEXT_TELEMETRY_DISABLED=1
RUN corepack enable
WORKDIR /repo
# Manifests first, so that a change to a page does not install everything again.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
COPY packages/api-client/package.json packages/api-client/
COPY packages/design-tokens/package.json packages/design-tokens/
RUN pnpm install --frozen-lockfile
COPY packages/ packages/
COPY apps/web/ apps/web/

ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_MEDIA_ORIGIN
ARG NEXT_PUBLIC_DOCUMENTS_ORIGIN
# A build with one of them missing would compile "undefined" into the app.
RUN test -n "$NEXT_PUBLIC_API_URL" && test -n "$NEXT_PUBLIC_MEDIA_ORIGIN" && test -n "$NEXT_PUBLIC_DOCUMENTS_ORIGIN" \
    || { echo "NEXT_PUBLIC_API_URL, NEXT_PUBLIC_MEDIA_ORIGIN and NEXT_PUBLIC_DOCUMENTS_ORIGIN must be given as build arguments" >&2; exit 1; }
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL \
    NEXT_PUBLIC_MEDIA_ORIGIN=$NEXT_PUBLIC_MEDIA_ORIGIN \
    NEXT_PUBLIC_DOCUMENTS_ORIGIN=$NEXT_PUBLIC_DOCUMENTS_ORIGIN \
    NEXT_OUTPUT=standalone
RUN pnpm --filter @maach/web build

# Node and nothing else: no shell, no package manager.
FROM gcr.io/distroless/nodejs22-debian12:nonroot
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
# The standalone build is the server and exactly the modules it uses, laid
# out as the workspace is. The compiled assets and the public files are not
# part of it and are put where the server looks for them.
COPY --from=build /repo/apps/web/.next/standalone ./
COPY --from=build /repo/apps/web/.next/static ./apps/web/.next/static
COPY --from=build /repo/apps/web/public ./apps/web/public
# The one place the server writes: resized pictures. With a read-only root
# filesystem, mount something writable here; losing it only costs resizing
# the pictures again.
VOLUME /app/apps/web/.next/cache
USER nonroot:nonroot
EXPOSE 3000
CMD ["apps/web/server.js"]
