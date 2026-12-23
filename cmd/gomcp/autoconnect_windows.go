package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type autoConnect struct {
	Name   string `json:"profile"`
	Digest string `json:"sha256"`
}

func authorization(name string, p profile) autoConnect {
	// Bind approval to the parsed profile, independent of YAML formatting.
	data, _ := json.Marshal(p)
	return autoConnect{name, fmt.Sprintf("%x", sha256.Sum256(data))}
}

func (a autoConnect) matches(name string, p profile) bool {
	return a.Name == name && p.valid() && a == authorization(name, p)
}

func (m *manager) autoPath() string {
	return filepath.Join(filepath.Dir(m.dir), "auto-connect.json")
}

func (m *manager) loadAutoConnect() error {
	data, err := os.ReadFile(m.autoPath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var a autoConnect
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	if !profileName(a.Name) || a.Digest == "" {
		return os.ErrInvalid
	}
	m.auto = a
	return nil
}

func (m *manager) setAutoConnect(a autoConnect) error {
	if a.Name == "" {
		if err := os.Remove(m.autoPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else {
		data, _ := json.Marshal(a)
		if err := writeFile(m.autoPath(), data, true); err != nil {
			return err
		}
	}
	m.auto = a
	return nil
}

func (m *manager) toggleAutoConnect() {
	var a autoConnect
	if m.autoCheck.Checked() {
		a = authorization(m.selected, m.current)
	}
	if err := m.setAutoConnect(a); err != nil {
		m.autoCheck.SetChecked(m.auto.matches(m.selected, m.current))
		alert(m.window, "Cannot save the automatic connection setting.")
	}
}

// Revoke before replacing or deleting the file, even for identical imports.
func (m *manager) revokeAutoConnect(name string) bool {
	if strings.EqualFold(m.auto.Name, name) {
		if err := m.setAutoConnect(autoConnect{}); err != nil {
			alert(m.window, "Cannot clear the automatic connection setting.")
			return false
		}
		m.autoCheck.SetChecked(false)
	}
	return true
}
