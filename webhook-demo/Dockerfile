# Multi-stage build: compile a static Go binary, then ship it in an empty image.
# The build stage runs on the builder's native platform and cross-compiles for the target.
FROM --platform=$BUILDPLATFORM golang:1.22 AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /webhook-server ./cmd/webhook-server

FROM scratch
COPY --from=build /webhook-server /webhook-server
# The server only needs to bind :8443, so it can run as any non-root UID.
USER 65532:65532
EXPOSE 8443
ENTRYPOINT ["/webhook-server"]
