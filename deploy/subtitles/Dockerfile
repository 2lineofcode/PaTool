FROM python:3.12-slim
WORKDIR /app
RUN pip install --no-cache-dir fastapi uvicorn python-multipart httpx
COPY bridge.py /app/bridge.py
RUN python bridge.py
CMD ["uvicorn", "bridge:app", "--host", "0.0.0.0", "--port", "9001"]
