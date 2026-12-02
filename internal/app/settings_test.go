package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSettingsEnvironmentExposesOnlyKnownConfiguration(t *testing.T) {
	t.Setenv("DOWNLOADS_DIR", "/mnt/media")
	t.Setenv("PATOOL_TERMINAL_SSH_PASSWORD", "fixture-secret")
	recorder := httptest.NewRecorder()
	settingsEnvironment(recorder, httptest.NewRequest("GET", "/api/settings/environment", nil))
	var values map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &values); err != nil {
		t.Fatal(err)
	}
	if values["DOWNLOADS_DIR"] != "/mnt/media" {
		t.Fatal("configured downloads path missing")
	}
	if _, found := values["PATOOL_TERMINAL_SSH_PASSWORD"]; found {
		t.Fatal("secret variable exposed")
	}
}
