// Package config reads cmshell's settings file: JSON, like VS Code's settings.json.
//
// Where it lives (os.UserConfigDir):
//
//	Windows  %AppData%\cmshell\settings.json
//	Linux    ~/.config/cmshell/settings.json
//	macOS    ~/Library/Application Support/cmshell/settings.json
//
// Example (every field is optional; missing ones keep their defaults):
//
//	{
//	  "tabSize": 4,
//	  "theme": "dark",
//	  "wordWrap": false,
//	  "maxFileSizeMB": 1024,
//	  "syntaxColors": true,
//	  "keys": { "f2": "save", "ctrl+d": "selectAll", "ctrl+h": "none" }
//	}
package config

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is every setting. The json names are what people write in the file.
type Config struct {
	TabSize       int               `json:"tabSize"`       // screen columns of a tab; spaces per level in new files
	Theme         string            `json:"theme"`         // "dark" or "light"
	WordWrap      bool              `json:"wordWrap"`      // wrap long lines instead of scrolling sideways
	MaxFileSizeMB int64             `json:"maxFileSizeMB"` // bigger files are refused (D2)
	SyntaxColors  bool              `json:"syntaxColors"`  // colour code by language
	Keys          map[string]string `json:"keys"`          // key → command, on top of the default shortcuts
}

// Default is what cmshell uses when there is no settings file.
func Default() Config {
	return Config{
		TabSize:       4,
		Theme:         "dark",
		MaxFileSizeMB: 1024,
		SyntaxColors:  true,
	}
}

// Path is where the settings file lives on this system.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cmshell", "settings.json"), nil
}

// Load reads the settings file at path. A missing file is not an error: it gives the
// defaults. A broken file gives the defaults AND an error that says what is wrong, so
// the editor still starts and can show the message.
func Load(path string) (Config, error) {
	c := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}

	// Decoding into the defaults keeps every field the file leaves out. json/v2 matches
	// names exactly, and with RejectUnknownMembers a misspelt "tabsize" is an error
	// instead of being silently ignored (the old encoding/json ignores case).
	if err := json.Unmarshal(data, &c, json.RejectUnknownMembers(true)); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if err := c.check(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// check refuses values that would break the editor.
func (c Config) check() error {
	if c.TabSize < 1 || c.TabSize > 16 {
		return fmt.Errorf("tabSize must be 1 to 16, got %d", c.TabSize)
	}
	if c.Theme != "dark" && c.Theme != "light" {
		return fmt.Errorf(`theme must be "dark" or "light", got %q`, c.Theme)
	}
	if c.MaxFileSizeMB < 1 || c.MaxFileSizeMB > 1024 {
		return fmt.Errorf("maxFileSizeMB must be 1 to 1024, got %d", c.MaxFileSizeMB)
	}
	return nil
}

// MaxFileSize is the limit in bytes.
func (c Config) MaxFileSize() int64 { return c.MaxFileSizeMB << 20 }
