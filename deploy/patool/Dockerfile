FROM node:26-alpine AS web
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /app
COPY go.mod go.sum main.go ./
COPY internal/ ./internal/
COPY --from=web /app/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /patool .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates wget ffmpeg && rm -rf /var/lib/apt/lists/*
COPY --from=server /patool /usr/local/bin/patool
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["patool"]
