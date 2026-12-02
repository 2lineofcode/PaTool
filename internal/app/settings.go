package app

import (
	"encoding/json"
	"net/http"
	"os"
)

func settingsEnvironment(w http.ResponseWriter, _ *http.Request) {
	// Only documented deployment settings belong in this response.
	keys := []string{
		"PATOOL_PORT", "DOWNLOADS_DIR", "BROWSER_APPARMOR_PROFILE",
		"ASR_MODEL", "WHISPER_CACHE_DIR", "KIYO_DATA_DIR", "KIYO_WEIGHTS_DIR",
		"TRANSLATE_MODELS_DIR", "TRANSLATE_MODELS_VOLUME", "TRANSLATE_MODELS_EXTERNAL",
		"PATOOL_TERMINAL_TAILSCALE_IP", "PATOOL_TERMINAL_SSH_ADDRESS",
		"PATOOL_TERMINAL_SSH_USER", "PATOOL_TERMINAL_SSH_HOST_KEY",
	}
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			values[key] = value
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(values)
}
