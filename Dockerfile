# BUILDPLATFORM keeps both build stages on the runner's native arch; the Go
# binary cross-compiles via GOARCH, so multi-arch images never pay QEMU.
#
# Every base is pinned by digest (multi-arch index) so a rebuild is the build
# that was reviewed. To bump: change the tag, then take the new index digest
# from `docker buildx imagetools inspect <tag>`. The Go tag must match the
# toolchain line in go.mod; GOTOOLCHAIN=local refuses a silent download.
FROM --platform=$BUILDPLATFORM node:22-alpine3.24@sha256:c61d3350ca158f233d0089b94230c2225bbad04cf25d7c7b9f7dd1a113ff8a75 AS dashboard
WORKDIR /src/dashboard
COPY dashboard/package.json dashboard/package-lock.json ./
RUN npm ci
COPY dashboard/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
ARG TARGETARCH
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
COPY mail-engine/go.mod mail-engine/go.sum ./mail-engine/
RUN go mod download
COPY . .
COPY --from=dashboard /src/dashboard/dist ./dashboard/dist
RUN CGO_ENABLED=0 GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o /lullmail-bin .

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
RUN apk add --no-cache ca-certificates su-exec tzdata
# A fixed high UID/GID: `adduser -S` picked 100, which on a typical host is
# a system account (dhcpcd), so that account owned secret.key on the host.
RUN addgroup -S -g 10001 lull && adduser -S -D -H -u 10001 -G lull lull
WORKDIR /app
COPY --from=build /lullmail-bin /app/lullmail
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["serve"]
