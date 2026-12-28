FROM ghcr.io/treehog2/kukkiri:0.19.8@sha256:0eba7717a889fc243cea8d416b7e536e59d8db965f64d794c59dfab8cc31614d AS runtime
ARG PATOOL_UID=1000
ARG PATOOL_GID=1000
RUN (getent group "$PATOOL_GID" >/dev/null || groupadd -g "$PATOOL_GID" patool-runtime) \
    && (getent passwd "$PATOOL_UID" >/dev/null || useradd -M -u "$PATOOL_UID" -g "$PATOOL_GID" -d /data patool-runtime)
USER ${PATOOL_UID}:${PATOOL_GID}

FROM runtime AS worker
COPY video-worker/api.py /opt/video-worker/api.py
EXPOSE 9010
ENTRYPOINT ["python3", "/opt/video-worker/api.py"]
CMD []
