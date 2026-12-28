ARG CODEFORMER_REVISION=b33cc7d639d6545bfcccc7e0bc6ae51f24e79c2b
FROM ubuntu:24.04 AS codeformer-source
ARG CODEFORMER_REVISION
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git \
    && git init /codeformer \
    && git -C /codeformer fetch --depth 1 https://github.com/sczhou/CodeFormer.git "$CODEFORMER_REVISION" \
    && git -C /codeformer checkout --detach FETCH_HEAD \
    && printf '__version__ = "1.4.2"\n__gitsha__ = "%s"\n' "$CODEFORMER_REVISION" > /codeformer/basicsr/version.py \
    && rm -rf /codeformer/.git /codeformer/assets /codeformer/inputs /codeformer/weights

# Convert the two legacy FaceLib checkpoints with a weights-only reader before packaging.
FROM python:3.12-slim AS facelib
RUN pip install --no-cache-dir --index-url https://download.pytorch.org/whl/cpu torch==2.8.0+cpu
WORKDIR /facelib
ADD --checksum=sha256:6d1de9c2944f2ccddca5f5e010ea5ae64a39845a86311af6fdf30841b0a5a16d https://github.com/sczhou/CodeFormer/releases/download/v0.1.0/detection_Resnet50_Final.pth .
ADD --checksum=sha256:3d558d8d0e42c20224f13cf5a29c79eba2d59913419f945545d8cf7b72920de2 https://github.com/sczhou/CodeFormer/releases/download/v0.1.0/parsing_parsenet.pth .
RUN python - <<'PYTHON'
from pathlib import Path
import torch
for path in Path.cwd().glob('*.pth'):
    torch.save(torch.load(path, map_location='cpu', weights_only=True), path)
    path.chmod(0o644)
PYTHON

FROM ubuntu:24.04
ARG CODEFORMER_REVISION
LABEL org.opencontainers.image.revision=$CODEFORMER_REVISION
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates python3 python3-venv \
    && rm -rf /var/lib/apt/lists/* \
    && python3 -m venv /opt/restore-venv
ENV PATH="/opt/restore-venv/bin:$PATH"
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install pip==25.3 \
    && pip install --timeout 60 --retries 6 --resume-retries 6 torch==2.16.0 torchvision==0.29.2
COPY restore/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
COPY --from=codeformer-source /codeformer /opt/codeformer
# PyTorch 2.16 removed torch.jit.script. Run swish in eager mode.
RUN sed -i '/^@torch\.jit\.script$/d' /opt/codeformer/basicsr/archs/vqgan_arch.py
COPY --from=facelib /facelib/*.pth /opt/facelib/
RUN sed -i 's|weights/facelib|/opt/facelib|g' /opt/codeformer/facelib/detection/__init__.py /opt/codeformer/facelib/parsing/__init__.py
RUN ln -s /weights/codeformer /opt/codeformer/weights
COPY restore/codeformer.py /opt/codeformer/patool_codeformer.py
COPY video-worker/api.py /opt/video-worker/api.py
WORKDIR /weights
ENV VIDEO_WORKER=restore RESTORE_VERSION=$CODEFORMER_REVISION
EXPOSE 9010
ENTRYPOINT ["python3", "/opt/video-worker/api.py"]
