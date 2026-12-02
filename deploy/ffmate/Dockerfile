FROM ghcr.io/welovemedia/ffmate@sha256:bb30c0ab565673f2e8dd6d07cbc43987310ad5ba371047f47ec6b593aa7e4ff8 AS upstream

# Upstream's Alpine FFmpeg has no NVENC; use a glibc runtime for NVIDIA drivers.
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg ca-certificates curl jq bash \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /app/db && chown 1000:1000 /app/db
COPY --from=upstream /app/ffmate /app/ffmate
COPY --chmod=755 ffmpeg-report.sh /usr/local/bin/patool-ffmpeg
WORKDIR /app
ENV HOME=/app/db PORT=3000 DATABASE=/app/db/sqlite.db MAX_CONCURRENT_TASKS=1 IDENTIFIER=patool
USER 1000:1000
EXPOSE 3000
CMD ["sh", "-c", "exec /app/ffmate server --ffmpeg=/usr/local/bin/patool-ffmpeg --labels=patool-compress --host=0.0.0.0 --port=\"$PORT\" --identifier=\"$IDENTIFIER\" --database=\"$DATABASE\" --max-concurrent-tasks=\"$MAX_CONCURRENT_TASKS\""]
