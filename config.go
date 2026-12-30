package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

const configFilename = ".image_to_word_config.json"

type savedImageConfig struct {
	Height float64 `json:"height"` // cm
	Width  float64 `json:"width"`  // cm
}

type savedConfig struct {
	Images map[string]savedImageConfig `json:"images"`
}

// loadConfig 读取文件夹里上次保存的排版配置并套用到图片上。
func loadConfig(folder string, items []*ImageItem) bool {
	data, err := os.ReadFile(filepath.Join(folder, configFilename))
	if err != nil {
		return false
	}
	var cfg savedConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return false
	}
	for _, item := range items {
		c, ok := cfg.Images[item.Name()]
		if !ok {
			continue
		}
		if c.Height > 0 {
			item.SetHeight(c.Height)
		}
		if c.Width > 0 {
			item.SetWidth(c.Width)
		}
	}
	return true
}

func saveConfig(folder string, items []*ImageItem) (string, error) {
	path := filepath.Join(folder, configFilename)
	cfg := savedConfig{Images: make(map[string]savedImageConfig, len(items))}
	for _, item := range items {
		cfg.Images[item.Name()] = savedImageConfig{
			Height: item.HeightCm,
			Width:  item.WidthCm,
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
