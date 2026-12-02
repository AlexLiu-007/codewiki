package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type ProjectConfig struct {
	DocsDir string `json:"docs_dir"`

	ServePort int `json:"serve_port,omitempty"`
}

const defaultDocsDir = ".codewiki/docs"
const defaultServePort = 9681

func configFilePath(root string) string {
	return filepath.Join(root, ".codewiki", "config.json")
}

func loadConfig(root string) ProjectConfig {
	cfg := ProjectConfig{DocsDir: defaultDocsDir, ServePort: defaultServePort}
	b, err := os.ReadFile(configFilePath(root))
	if err != nil {
		return cfg
	}
	var onDisk ProjectConfig
	if err := json.Unmarshal(b, &onDisk); err != nil {
		return cfg
	}
	if onDisk.DocsDir != "" {
		cfg.DocsDir = onDisk.DocsDir
	}
	if onDisk.ServePort > 0 {
		cfg.ServePort = onDisk.ServePort
	}
	return cfg
}

func saveConfig(root string, cfg ProjectConfig) error {
	p := configFilePath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

func resolveDocsDir(root, explicit string) string {
	if explicit != "" {
		if filepath.IsAbs(explicit) {
			return explicit
		}
		return filepath.Join(root, explicit)
	}
	cfg := loadConfig(root)
	if filepath.IsAbs(cfg.DocsDir) {
		return cfg.DocsDir
	}
	return filepath.Join(root, cfg.DocsDir)
}
