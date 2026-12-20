package settings

import (
	"os"
	"path/filepath"
	"testing"

	"weather-bigscreen/internal/config"
)

func TestStoreMemoryOnly(t *testing.T) {
	for _, path := range []string{"", "none", "off", "memory", "disabled"} {
		store := NewStore(path)
		if store.Persistent() || store.Path() != "" {
			t.Errorf("NewStore(%q) should be memory-only", path)
		}
		if _, found, err := store.Load(); err != nil || found {
			t.Errorf("memory Load: found=%v err=%v", found, err)
		}
		if err := store.Save(config.Overrides{ActiveSource: "mock"}); err != nil {
			t.Errorf("memory Save: %v", err)
		}
	}
	var nilStore *Store
	if nilStore.Persistent() || nilStore.Path() != "" {
		t.Error("nil store should not be persistent")
	}
	if err := nilStore.Save(config.Overrides{}); err != nil {
		t.Errorf("nil Save: %v", err)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "data")
	path := filepath.Join(dir, "settings.json")
	store := NewStore(path)
	if !store.Persistent() || store.Path() != path {
		t.Fatalf("store not persistent: %q", store.Path())
	}
	if _, found, err := store.Load(); err != nil || found {
		t.Fatalf("missing file should not error: found=%v err=%v", found, err)
	}

	disabled := false
	want := config.Overrides{
		ActiveSource:    "qweather",
		FallbackEnabled: &disabled,
		Fields: map[string]string{
			config.FieldQWeatherAPIKey:  "secret-key",
			config.FieldQWeatherAPIHost: "https://qw.example.test",
		},
	}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, found, err := store.Load()
	if err != nil || !found {
		t.Fatalf("Load: found=%v err=%v", found, err)
	}
	if got.ActiveSource != want.ActiveSource || got.FallbackEnabled == nil || *got.FallbackEnabled {
		t.Errorf("loaded overrides wrong: %+v", got)
	}
	if got.Fields[config.FieldQWeatherAPIKey] != "secret-key" || got.Fields[config.FieldQWeatherAPIHost] != "https://qw.example.test" {
		t.Errorf("loaded fields wrong: %+v", got.Fields)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if runtimeIsUnix() && info.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode = %o, want 600", info.Mode().Perm())
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temporary file should be gone, err=%v", err)
	}

	// Saving again replaces the file.
	got.ActiveSource = "mock"
	if err := store.Save(got); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	again, _, _ := store.Load()
	if again.ActiveSource != "mock" {
		t.Errorf("replaced active = %q", again.ActiveSource)
	}
}

func TestStoreCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewStore(path).Load(); err == nil {
		t.Error("expected decode error for corrupt settings file")
	}
	if err := os.WriteFile(path, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := NewStore(path).Load(); err != nil || found {
		t.Errorf("empty file should be treated as missing: found=%v err=%v", found, err)
	}
}
