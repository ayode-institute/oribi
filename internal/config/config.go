// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package config reads Oribi's optional configuration file.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrConfig classifies a configuration that cannot be used.
var ErrConfig = errors.New("oribi configuration refused")

// Version is the only configuration file version this reader accepts.
const Version = 1

// MaxFilesystems is the most filesystem gauges the header band can show.
const MaxFilesystems = 4

// Config is the optional Oribi configuration.
type Config struct {
	Version     int      `json:"version"`
	Filesystems []string `json:"filesystems"`
	// Assistant is accepted for files written by earlier Oribi releases and is
	// ignored: Eland owns the assistant and its configuration now.
	Assistant json.RawMessage `json:"assistant,omitempty"`
}

// DefaultFilesystems are the monitored paths used when the configuration file
// does not name any.
func DefaultFilesystems() []string {
	return []string{"/", "/home", "/tmp"}
}

// Defaults returns the configuration used when no configuration file exists.
func Defaults() Config {
	return Config{Version: Version, Filesystems: DefaultFilesystems()}
}

// DefaultPath returns the operator's Oribi configuration file, honoring XDG.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "oribi", "config.json"), nil
}

// Load reads one Oribi configuration file. An absent file returns the operating
// system's not-exist error so the caller can distinguish absence from a refusal.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var config Config
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("%w: %s: %v", ErrConfig, path, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Config{}, fmt.Errorf("%w: %s: unexpected trailing content", ErrConfig, path)
	}
	if config.Version != Version {
		return Config{}, fmt.Errorf("%w: %s: version %d is not %d", ErrConfig, path, config.Version, Version)
	}
	if config.Filesystems == nil {
		config.Filesystems = DefaultFilesystems()
	} else if err := validateFilesystems(config.Filesystems); err != nil {
		return Config{}, fmt.Errorf("%w: %s: %v", ErrConfig, path, err)
	}
	return config, nil
}

// Resolve loads the named configuration file, or the default file when path is
// empty. An absent default file yields Defaults; an explicitly named missing
// file and any malformed file are refused.
func Resolve(path string) (Config, error) {
	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			return Defaults(), nil
		}
		config, err := Load(defaultPath)
		if errors.Is(err, os.ErrNotExist) {
			return Defaults(), nil
		}
		return config, err
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return Config{}, fmt.Errorf("%w: configuration %q is not a clean absolute path", ErrConfig, path)
	}
	config, err := Load(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("%w: configuration %s: %v", ErrConfig, path, err)
		}
		return Config{}, err
	}
	return config, nil
}

func validateFilesystems(paths []string) error {
	if len(paths) < 1 || len(paths) > MaxFilesystems {
		return fmt.Errorf("filesystems must name between 1 and %d paths (got %d)", MaxFilesystems, len(paths))
	}
	seen := make(map[string]bool, len(paths))
	for index, path := range paths {
		if path == "" || path != strings.TrimSpace(path) {
			return fmt.Errorf("filesystems[%d] must be a non-empty path without surrounding whitespace", index)
		}
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return fmt.Errorf("filesystems[%d] %q is not a clean absolute path", index, path)
		}
		if seen[path] {
			return fmt.Errorf("filesystems[%d] %q duplicates an earlier path", index, path)
		}
		seen[path] = true
	}
	return nil
}
