"""Download the configured Faster Whisper weights without loading them on the GPU."""
from app.config import CONFIG
from faster_whisper.utils import download_model

location = download_model(CONFIG.MODEL_NAME, cache_dir=CONFIG.MODEL_PATH)
print(f"Whisper {CONFIG.MODEL_NAME} ready: {location}")
