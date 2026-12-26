package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func presetFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "DSO-510 Studio", "generator.json")
}

// Пустое тело читает пресеты генератора, непустое заменяет их.
func presets(name string, body []byte) ([]byte, error) {
	if name == "" {
		return nil, errors.New("нет папки настроек")
	}
	if len(body) > 0 {
		if !json.Valid(body) || body[0] != '[' {
			return nil, errors.New("неверный список пресетов")
		}
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(name+".tmp", body, 0644); err != nil {
			return nil, err
		}
		return body, os.Rename(name+".tmp", name)
	}
	b, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) || err == nil && !json.Valid(b) {
		return []byte("[]"), nil
	}
	return b, err
}
