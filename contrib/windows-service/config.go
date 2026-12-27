// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Config describes one Windows service and the console program it runs.
type Config struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	// Command is the absolute path of the program.
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Dir     string            `json:"dir"`
	Env     map[string]string `json:"env"`
	// Log receives the output of the program and the messages of the wrapper.
	Log string `json:"log"`
	// StopTimeoutSeconds is how long the program may take to stop before it is killed.
	StopTimeoutSeconds int `json:"stopTimeoutSeconds"`
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{StopTimeoutSeconds: 30}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Name == "" {
		return nil, errors.New("name is required")
	}
	if !filepath.IsAbs(cfg.Command) {
		return nil, errors.New("command must be an absolute path")
	}
	if !filepath.IsAbs(cfg.Log) {
		return nil, errors.New("log must be an absolute path")
	}
	if cfg.StopTimeoutSeconds <= 0 {
		return nil, errors.New("stopTimeoutSeconds must be positive")
	}
	if cfg.Dir == "" {
		cfg.Dir = filepath.Dir(cfg.Command)
	}
	if cfg.DisplayName == "" {
		cfg.DisplayName = cfg.Name
	}
	return cfg, nil
}

func (c *Config) stopTimeout() time.Duration {
	return time.Duration(c.StopTimeoutSeconds) * time.Second
}

func (c *Config) environ() []string {
	env := os.Environ()
	for k, v := range c.Env {
		env = append(env, k+"="+v) // os/exec keeps the last value of a duplicate
	}
	return env
}
