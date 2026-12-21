package starter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Every block the theme declares names an icon; newEnv loading the theme proves the names are accepted.
func TestThemeBlocksHaveIcons(t *testing.T) {
	files, err := filepath.Glob("blocks/*.schema.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no block schemas: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var b struct {
			Icon string `json:"icon"`
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if b.Icon == "" {
			t.Errorf("%s has no icon", f)
		}
	}
	newEnv(t)
}
