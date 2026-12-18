FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates sqlite3 && rm -rf /var/lib/apt/lists/*
RUN useradd --system --uid 10001 app
RUN mkdir -p /data && chown 10001:10001 /data
WORKDIR /app
COPY --from=build /out/server /app/server
USER 10001
EXPOSE 8080
ENV LISTEN_ADDR=:8080 DB_PATH=/data/guestbook.db
VOLUME ["/data"]
ENTRYPOINT ["/app/server"]
