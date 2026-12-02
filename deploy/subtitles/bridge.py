import threading

import httpx
from fastapi import FastAPI, File, HTTPException, UploadFile
from fastapi.responses import Response

app = FastAPI(title="Japanese audio/video → Indonesian subtitles")
busy = threading.Lock()


def timestamp(seconds):
    milliseconds = round(float(seconds) * 1000)
    hours, milliseconds = divmod(milliseconds, 3600000)
    minutes, milliseconds = divmod(milliseconds, 60000)
    seconds, milliseconds = divmod(milliseconds, 1000)
    return f"{hours:02}:{minutes:02}:{seconds:02},{milliseconds:03}"


def subtitles(segments, texts):
    if len(segments) != len(texts):
        raise ValueError("Translation returned a different number of segments")
    return "\n\n".join(
        f"{i}\n{timestamp(s['start'])} --> {timestamp(s['end'])}\n{t.strip()}"
        for i, (s, t) in enumerate(zip(segments, texts), 1)
    ) + "\n"


@app.post("/jp-to-id", response_class=Response)
def jp_to_id(file: UploadFile = File(...)):
    """Upload Japanese audio/video; download Indonesian SRT with original timestamps."""
    if not busy.acquire(blocking=False):
        raise HTTPException(409, "Another subtitle job is running; try again after it finishes")
    try:
        with httpx.Client(timeout=7200) as client:
            response = client.post(
                "http://whisper:9000/asr",
                params={"task": "translate", "language": "ja", "output": "json", "vad_filter": "true"},
                files={"audio_file": (file.filename or "audio", file.file, file.content_type)},
            )
            response.raise_for_status()
            segments = response.json()["segments"]
            texts = []
            for offset in range(0, len(segments), 20):
                response = client.post("http://translate:5000/translate", json={
                    "q": [s["text"] for s in segments[offset:offset + 20]],
                    "source": "en", "target": "id", "format": "text",
                })
                response.raise_for_status()
                texts.extend(response.json()["translatedText"])
        return Response(subtitles(segments, texts), media_type="application/x-subrip",
                        headers={"Content-Disposition": 'attachment; filename="subtitles.id.srt"'})
    except (httpx.HTTPError, KeyError, ValueError, TypeError) as error:
        raise HTTPException(502, f"Transcription/translation failed: {error}") from error
    finally:
        file.file.close()
        busy.release()


if __name__ == "__main__":
    assert timestamp(3661.234) == "01:01:01,234"
    assert timestamp(59.9996) == "00:01:00,000"
    assert subtitles([{"start": 1, "end": 2}], ["Halo"]) == "1\n00:00:01,000 --> 00:00:02,000\nHalo\n"
    try:
        subtitles([{"start": 1, "end": 2}], [])
        raise AssertionError("Missing segment was not rejected")
    except ValueError:
        pass
    print("Subtitle timestamp and segment checks passed")
