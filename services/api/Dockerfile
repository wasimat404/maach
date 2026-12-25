# The API and the worker: one binary, one image.
#
#   docker build -f services/api/Dockerfile -t maach-api .
#
#   maach-api                  serve HTTP on HTTP_ADDR
#   maach-api worker           the background worker
#   maach-api migrate up       apply the schema
#   maach-api db-roles apply   create the database roles
#   maach-api probe URL        exit 0 if URL answers 2xx (the health check)

# The version go.mod names, patch release included.
FROM docker.io/library/golang:1.26.12-bookworm AS build
WORKDIR /src
# Dependencies first, so that a change to our own code does not fetch them again.
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api/ ./
# A static binary: the final image has no C library to link against.
RUN CGO_ENABLED=0 GOFLAGS=-trimpath go build -ldflags="-s -w" -o /out/api ./cmd/api

# Nothing but the binary, CA certificates and time zones: no shell, no package
# manager, nothing to run if someone did get in. The time zone data matters:
# shop hours and regular orders are reckoned in Asia/Kolkata.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
# uid 65532. The process writes nothing to disk, so the root filesystem can
# be mounted read-only by whatever runs it.
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
