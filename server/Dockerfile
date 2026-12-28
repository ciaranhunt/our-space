FROM golang:1.25.5-bookworm AS build
WORKDIR /src
RUN apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=1 go build -trimpath -ldflags='-s -w' -o /out/our-space-api .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/* && mkdir -p /app/data && chown 10001:10001 /app/data
COPY --from=build /out/our-space-api /usr/local/bin/our-space-api
ENV HOST=0.0.0.0 PORT=3000 DATABASE_PATH=/app/data/our-space.sqlite
USER 10001:10001
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD curl --fail --silent http://127.0.0.1:3000/health || exit 1
ENTRYPOINT ["/usr/local/bin/our-space-api"]
