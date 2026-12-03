FROM ghcr.io/treehog2/kukkiri@sha256:641ea90c0914559008977c201bf04c57a69f650d2a1827b38f99bb4961aa2d52 AS runtime
ARG PATOOL_UID=1000
ARG PATOOL_GID=1000
RUN (getent group "$PATOOL_GID" >/dev/null || groupadd -g "$PATOOL_GID" patool-runtime) \
    && (getent passwd "$PATOOL_UID" >/dev/null || useradd -M -u "$PATOOL_UID" -g "$PATOOL_GID" -d /data patool-runtime)
USER ${PATOOL_UID}:${PATOOL_GID}

FROM runtime AS worker
COPY api.py /opt/patool-kiyo/api.py
EXPOSE 9010
ENTRYPOINT ["python3", "/opt/patool-kiyo/api.py"]
CMD []
