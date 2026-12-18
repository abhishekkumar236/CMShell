package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || !reflect.DeepEqual(c, Default()) {
		t.Errorf("got %+v, %v", c, err)
	}
}

func TestFileOverridesOnlyWhatItSets(t *testing.T) {
	c, err := Load(write(t, `{"tabSize": 2, "keys": {"ctrl+d": "selectAll"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.TabSize != 2 || c.Keys["ctrl+d"] != "selectAll" {
		t.Errorf("not read: %+v", c)
	}
	if c.Theme != "dark" || c.MaxFileSizeMB != 1024 || !c.SyntaxColors {
		t.Errorf("defaults lost: %+v", c)
	}
	if c.MaxFileSize() != 1<<30 {
		t.Errorf("MaxFileSize %d", c.MaxFileSize())
	}
}

func TestBrokenFilesAreReported(t *testing.T) {
	tests := []struct {
		name, content, wantInError string
	}{
		{"not JSON", `{tabSize: 2}`, "invalid character"},
		{"misspelt setting (wrong case)", `{"tabsize": 2}`, `unknown object member name "tabsize"`},
		{"wrong type", `{"tabSize": "2"}`, "tabSize"},
		{"tab size too big", `{"tabSize": 40}`, "tabSize must be 1 to 16"},
		{"unknown theme", `{"theme": "blue"}`, `theme must be "dark" or "light"`},
		{"file limit over 1 GB", `{"maxFileSizeMB": 5000}`, "maxFileSizeMB must be 1 to 1024"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := write(t, tt.content)
			c, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tt.wantInError) {
				t.Fatalf("error %v, want it to mention %q", err, tt.wantInError)
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("the error should name the file: %v", err)
			}
			if !reflect.DeepEqual(c, Default()) {
				t.Errorf("a broken file should give the defaults, got %+v", c)
			}
		})
	}
}

func TestPathEndsInCmshellSettings(t *testing.T) {
	p, err := Path()
	if err != nil {
		t.Skip("no config folder on this system:", err)
	}
	if !strings.HasSuffix(p, filepath.Join("cmshell", "settings.json")) {
		t.Errorf("path %q", p)
	}
}
