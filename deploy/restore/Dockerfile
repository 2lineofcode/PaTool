ARG CODEFORMER_REVISION=b33cc7d639d6545bfcccc7e0bc6ae51f24e79c2b
FROM ubuntu:24.04 AS codeformer-source
ARG CODEFORMER_REVISION
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git \
    && git init /codeformer \
    && git -C /codeformer fetch --depth 1 https://github.com/sczhou/CodeFormer.git "$CODEFORMER_REVISION" \
    && git -C /codeformer checkout --detach FETCH_HEAD \
    && printf '__version__ = "1.4.2"\n__gitsha__ = "%s"\n' "$CODEFORMER_REVISION" > /codeformer/basicsr/version.py \
    && rm -rf /codeformer/.git /codeformer/assets /codeformer/inputs /codeformer/weights

FROM ubuntu:24.04
ARG CODEFORMER_REVISION
LABEL org.opencontainers.image.revision=$CODEFORMER_REVISION
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates python3 python3-venv \
    && rm -rf /var/lib/apt/lists/* \
    && python3 -m venv /opt/restore-venv
ENV PATH="/opt/restore-venv/bin:$PATH"
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install pip==25.3 \
    && pip install --timeout 60 --retries 6 --resume-retries 6 torch==2.8.0 torchvision==0.23.0
COPY restore/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
COPY --from=codeformer-source /codeformer /opt/codeformer
RUN ln -s /weights/codeformer /opt/codeformer/weights
COPY restore/codeformer.py /opt/codeformer/patool_codeformer.py
COPY video-worker/api.py /opt/video-worker/api.py
WORKDIR /weights
ENV VIDEO_WORKER=restore RESTORE_VERSION=$CODEFORMER_REVISION
EXPOSE 9010
ENTRYPOINT ["python3", "/opt/video-worker/api.py"]
