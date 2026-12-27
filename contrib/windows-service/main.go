// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

// Command service-wrapper runs a console program as a Windows service.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/debug"
	"golang.org/x/sys/windows/svc/mgr"
)

const usage = `usage: service-wrapper <command> -config <file.json>

  run        run the program; the service manager uses this, in a terminal Ctrl+C stops it
  install    register the service, or update it if it is registered (administrator)
  uninstall  remove the service (administrator)
`

func main() {
	if err := mainErr(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "service-wrapper:", err)
		os.Exit(1)
	}
}

func mainErr(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	configPath := flags.String("config", "", "configuration file")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	path, err := filepath.Abs(*configPath)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}

	switch args[0] {
	case "run":
		isService, err := svc.IsWindowsService()
		if err != nil {
			return err
		}
		if isService {
			return svc.Run(cfg.Name, &service{cfg})
		}
		return debug.Run(cfg.Name, &service{cfg})
	case "install":
		return install(cfg, path)
	case "uninstall":
		return uninstall(cfg)
	}
	return errors.New(usage)
}

func install(cfg *Config, configPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck

	// A virtual account: Windows creates it with the service, it has no password and only the rights granted to it.
	want := mgr.Config{
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:        mgr.StartAutomatic,
		ErrorControl:     mgr.ErrorNormal,
		ServiceStartName: `NT SERVICE\` + cfg.Name,
		DisplayName:      cfg.DisplayName,
		Description:      cfg.Description,
	}
	args := []string{"run", "-config", configPath}
	s, err := m.OpenService(cfg.Name)
	switch {
	case errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST):
		if s, err = m.CreateService(cfg.Name, exe, want, args...); err != nil {
			return fmt.Errorf("CreateService: %w", err)
		}
	case err != nil:
		return fmt.Errorf("OpenService: %w", err)
	default:
		want.BinaryPathName = windows.ComposeCommandLine(append([]string{exe}, args...))
		if err := s.UpdateConfig(want); err != nil {
			_ = s.Close()
			return fmt.Errorf("UpdateConfig: %w", err)
		}
	}
	defer s.Close()

	restart := func(delay time.Duration) mgr.RecoveryAction {
		return mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: delay}
	}
	// The last action repeats for every later failure.
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		restart(5 * time.Second), restart(15 * time.Second), restart(time.Minute),
	}, 24*60*60); err != nil {
		return fmt.Errorf("SetRecoveryActions: %w", err)
	}
	// Without this, only a crash of the wrapper counts, not an error it reports.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return fmt.Errorf("SetRecoveryActionsOnNonCrashFailures: %w", err)
	}
	return nil
}

func uninstall(cfg *Config) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck
	s, err := m.OpenService(cfg.Name)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Delete()
}
