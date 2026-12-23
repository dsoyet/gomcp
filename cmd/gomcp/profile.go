package main

import (
	"bytes"
	"errors"
	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/windows"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type command struct {
	Channel string `yaml:"channel"`
	Command string `yaml:"command"`
}

type profile struct {
	MCP struct {
		Commands []command `yaml:"commands,omitempty"`
	} `yaml:"mcp,omitempty"`
	Version int `yaml:"config_version"`
	Control struct {
		URL string `yaml:"base_url"`
		ID  string `yaml:"tunnel_id"`
		Key string `yaml:"api_key"`
	} `yaml:"control_plane"`
}

var invalid = errors.New("Check YAML version 1, HTTPS URL, Tunnel ID, API key and optional single main MCP command.")

func (p profile) command() string {
	if len(p.MCP.Commands) == 0 {
		return ""
	}
	return p.MCP.Commands[0].Command
}

func (p profile) valid() bool {
	if cmds := p.MCP.Commands; len(cmds) > 0 {
		c := p.command()
		if len(cmds) != 1 || cmds[0].Channel != "main" || strings.TrimSpace(c) == "" || strings.ContainsAny(c, "\r\n\x00") || strings.Contains(c, p.Control.Key) {
			return false
		}
	}
	c := p.Control
	u, err := url.Parse(c.URL)
	return p.Version == 1 && err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.HasPrefix(c.ID, "tunnel_") && len(c.ID) > 7 && c.Key != "" && !strings.ContainsAny(c.ID+c.Key, " \r\n\t")
}

func readProfile(path string) (profile, error) {
	var p profile
	b, err := os.ReadFile(path)
	if err != nil {
		return p, errors.New("Cannot read profile.")
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF || !p.valid() {
		return profile{}, invalid
	}
	return p, nil
}

func profileName(name string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	base = strings.TrimSpace(base)
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if len(base) == 4 && (base[:3] == "COM" || base[:3] == "LPT") && base[3] >= '0' && base[3] <= '9' {
		return false
	}
	return filepath.IsLocal(name) && !strings.ContainsAny(name, `<>:"/\|?*`) && strings.Trim(name, " .") == name && (strings.EqualFold(filepath.Ext(name), ".yaml") || strings.EqualFold(filepath.Ext(name), ".yml"))
}

func save(path string, p profile, replace bool) error {
	if !p.valid() {
		return invalid
	}
	data, err := yaml.Marshal(p)
	if err != nil {
		return invalid
	}
	return writeFile(path, data, replace)
}

func writeFile(path string, data []byte, replace bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".gomcp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	src, err := windows.UTF16PtrFromString(f.Name())
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, 0)
}
