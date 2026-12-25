# One image for every role: the arguments pick it (serve, worker, cron, migrate).
FROM --platform=$BUILDPLATFORM golang:1.26 AS build
# Another module proxy, where the default is out of reach.
ARG GOPROXY=https://proxy.golang.org,direct
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# With .git, so `version` reports the commit.
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/app ./cmd/app

# No shell and no package manager; runs as user 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
CMD ["serve"]
