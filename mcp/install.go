package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// addServer adds or updates mcpServers.dso510 and keeps everything else.
func addServer(old []byte, exe string) ([]byte, error) {
	root, servers := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	old = bytes.TrimSpace(bytes.TrimPrefix(old, []byte("\xef\xbb\xbf")))
	if len(old) > 0 {
		if err := json.Unmarshal(old, &root); err != nil {
			return nil, err
		}
	}
	if raw, ok := root["mcpServers"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return nil, err
		}
	}
	if root == nil || servers == nil {
		return nil, errors.New("unexpected null")
	}
	enc := func(v any) json.RawMessage {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.Encode(v)
		return bytes.TrimSpace(b.Bytes())
	}
	servers["dso510"] = enc(obj{"command": exe, "args": []string{}})
	root["mcpServers"] = enc(servers)
	var out bytes.Buffer
	err := json.Indent(&out, enc(root), "", "  ")
	return append(out.Bytes(), '\n'), err
}

func updateConfig(name, exe string) error {
	old, err := os.ReadFile(name)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	b, err := addServer(old, exe)
	if err != nil {
		return fmt.Errorf("файл настроек не разобран, он не изменён: %w", err)
	}
	if len(old) > 0 {
		if err := os.WriteFile(name+".before-dso510-"+time.Now().Format("20060102-150405"), old, 0600); err != nil {
			return err
		}
	}
	tmp := name + ".dso510.tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

func install() error {
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if local == "" || roaming == "" {
		return errors.New("установщик работает только в Windows")
	}
	dirs, _ := filepath.Glob(filepath.Join(local, "Packages", "Claude_*", "LocalCache", "Roaming", "Claude"))
	dirs = append(dirs, filepath.Join(roaming, "Claude"))
	var found []string
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			found = append(found, d)
		}
	}
	if found == nil {
		return errors.New("папка настроек приложения Claude не найдена. Запустите Claude хотя бы один раз")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	exe := filepath.Join(local, "DSO510-MCP", "dso510-mcp.exe")
	if !strings.EqualFold(self, exe) {
		if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(exe, b, 0755); err != nil {
			return fmt.Errorf("%w. Если Claude запущен, закройте его полностью и повторите", err)
		}
	}
	fmt.Println("Программа:", exe)
	for _, d := range found {
		name := filepath.Join(d, "claude_desktop_config.json")
		if err := updateConfig(name, exe); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		fmt.Println("Настройки:", name)
	}
	return nil
}

// wizard runs when the program is started by a double click instead of by Claude.
func wizard() {
	in := bufio.NewReader(os.Stdin)
	fmt.Print("DSO-510 MCP ", version, "\n\nПодключить осциллограф DSO-510 к приложению Claude?\n",
		"Сначала полностью закройте Claude: значок возле часов, правая кнопка, Quit.\n\nНажмите Enter, чтобы установить, или закройте окно. ")
	if _, err := in.ReadString('\n'); err != nil {
		return
	}
	if err := install(); err != nil {
		fmt.Println("\nНЕ УСТАНОВЛЕНО:", err)
	} else {
		fmt.Println("\nГОТОВО. Запустите Claude. Прежние настройки сохранены рядом, в файле с пометкой before-dso510.")
	}
	fmt.Print("\nНажмите Enter, чтобы закрыть. ")
	in.ReadString('\n')
}
