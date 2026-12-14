package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type mediaVideo struct {
	Codec       string  `json:"codec"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	FPS         float64 `json:"fps"`
	PixelFormat string  `json:"pixelFormat"`
}
type mediaAudio struct {
	Codec      string `json:"codec"`
	Channels   int    `json:"channels"`
	SampleRate int    `json:"sampleRate"`
	BitRate    int64  `json:"bitRate"`
}
type mediaSubtitle struct {
	Codec    string `json:"codec"`
	Language string `json:"language"`
	Title    string `json:"title"`
	Default  bool   `json:"default"`
	Forced   bool   `json:"forced"`
	pipeline bool
}
type mediaMetadata struct {
	Size      int64           `json:"size"`
	Duration  float64         `json:"duration"`
	BitRate   int64           `json:"bitRate"`
	Format    string          `json:"format"`
	Video     *mediaVideo     `json:"video,omitempty"`
	Audio     []mediaAudio    `json:"audio"`
	Subtitles []mediaSubtitle `json:"subtitles"`
}

func positiveNumber(value string) float64 {
	n, _ := strconv.ParseFloat(value, 64)
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	return n
}
func mediaFPS(value string) float64 {
	parts := strings.Split(value, "/")
	if len(parts) == 1 {
		return positiveNumber(value)
	}
	if len(parts) != 2 {
		return 0
	}
	denominator := positiveNumber(parts[1])
	if denominator == 0 {
		return 0
	}
	return positiveNumber(parts[0]) / denominator
}
func decodeMediaMetadata(data []byte) (mediaMetadata, error) {
	var probe struct {
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
			Name     string `json:"format_name"`
		} `json:"format"`
		Streams []struct {
			Type        string `json:"codec_type"`
			Codec       string `json:"codec_name"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			AverageFPS  string `json:"avg_frame_rate"`
			FrameRate   string `json:"r_frame_rate"`
			PixelFormat string `json:"pix_fmt"`
			Channels    int    `json:"channels"`
			SampleRate  string `json:"sample_rate"`
			BitRate     string `json:"bit_rate"`
			Tags        struct {
				Language    string `json:"language"`
				Title       string `json:"title"`
				HandlerName string `json:"handler_name"`
			} `json:"tags"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
				Default     int `json:"default"`
				Forced      int `json:"forced"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return mediaMetadata{}, err
	}
	result := mediaMetadata{Duration: positiveNumber(probe.Format.Duration), Format: probe.Format.Name, Audio: []mediaAudio{}, Subtitles: []mediaSubtitle{}}
	result.BitRate, _ = strconv.ParseInt(probe.Format.BitRate, 10, 64)
	for _, stream := range probe.Streams {
		if stream.Type == "video" && stream.Disposition.AttachedPic == 0 && result.Video == nil {
			fps := mediaFPS(stream.AverageFPS)
			if fps == 0 {
				fps = mediaFPS(stream.FrameRate)
			}
			result.Video = &mediaVideo{stream.Codec, stream.Width, stream.Height, fps, stream.PixelFormat}
		}
		if stream.Type == "audio" {
			sampleRate, _ := strconv.Atoi(stream.SampleRate)
			bitRate, _ := strconv.ParseInt(stream.BitRate, 10, 64)
			result.Audio = append(result.Audio, mediaAudio{stream.Codec, stream.Channels, sampleRate, bitRate})
		}
		if stream.Type == "subtitle" {
			result.Subtitles = append(result.Subtitles, mediaSubtitle{
				Codec: stream.Codec, Language: stream.Tags.Language, Title: stream.Tags.Title,
				Default: stream.Disposition.Default != 0, Forced: stream.Disposition.Forced != 0,
				pipeline: stream.Tags.Title == pipelineSubtitleTitle || stream.Tags.HandlerName == pipelineSubtitleTitle,
			})
		}
	}
	if result.Video == nil && len(result.Audio) == 0 {
		return result, fmt.Errorf("no media streams")
	}
	return result, nil
}

type probeBuffer struct{ bytes.Buffer }

func (b *probeBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 1<<20 {
		return 0, fmt.Errorf("metadata too large")
	}
	return b.Buffer.Write(p)
}
func probeMediaFile(ctx context.Context, file *os.File) (mediaMetadata, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", "mov,matroska,webm,avi,mpegts,mpeg,ogg,mp3,wav,flac,aac,aiff,m4v", "-show_entries", "format=duration,format_name,bit_rate:stream=codec_type,codec_name,width,height,avg_frame_rate,r_frame_rate,pix_fmt,bit_rate,sample_rate,channels:stream_disposition=attached_pic,default,forced:stream_tags=language,title,handler_name", "-of", "json", "/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{file}
	var output probeBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return mediaMetadata{}, fmt.Errorf("Metadata media tidak bisa dibaca.")
	}
	result, err := decodeMediaMetadata(output.Bytes())
	if err != nil {
		return result, fmt.Errorf("Metadata media tidak valid.")
	}
	info, err := file.Stat()
	if err != nil {
		return result, err
	}
	result.Size = info.Size()
	return result, nil
}
func mediaMetadataHandler(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("path")
		if !validFilePath(name) || name == "." {
			http.Error(w, "Path file tidak valid.", 400)
			return
		}
		root, err := os.OpenRoot(directory)
		if err != nil {
			http.Error(w, "Downloads tidak tersedia.", 503)
			return
		}
		defer root.Close()
		parts := strings.Split(name, "/")
		for i := range parts {
			info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				http.Error(w, "File tidak tersedia atau berupa symlink.", 404)
				return
			}
		}
		file, err := root.Open(name)
		if err != nil {
			http.Error(w, "File tidak tersedia.", 404)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.Error(w, "Bukan file media.", 400)
			return
		}
		metadata, err := probeMediaFile(r.Context(), file)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(metadata)
	}
}
