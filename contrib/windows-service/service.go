// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"golang.org/x/sys/windows/svc"
)

// Service-specific exit codes. Any of them makes the service manager run its recovery actions.
const (
	exitStartFailed = 1
	exitChildExited = 2
)

type service struct {
	cfg *Config
}

func logf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "%s [service-wrapper] %s\n", time.Now().Format("2006/01/02 15:04:05"), fmt.Sprintf(format, args...))
}

// Execute implements svc.Handler.
func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	log, err := openLog(s.cfg.Log)
	if err != nil {
		return true, exitStartFailed
	}
	defer log.Close()

	c, err := startChild(s.cfg, log)
	if err != nil {
		logf(log, "cannot start %s: %v", s.cfg.Command, err)
		return true, exitStartFailed
	}
	defer c.close()
	logf(log, "started %s, PID %d", s.cfg.Command, c.cmd.Process.Pid)

	// Preshutdown, unlike shutdown, gives the program time before Windows starts ending processes.
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptPreShutdown}
	status <- running
	for {
		select {
		case err := <-c.done:
			// The program is not supposed to end by itself, so even exit code 0 is a failure.
			logf(log, "program ended without a stop request: %v", describeExit(err))
			return true, exitChildExited
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- running
			case svc.Stop, svc.PreShutdown:
				logf(log, "stopping")
				s.stop(c, log, status)
				return false, 0
			}
		}
	}
}

func (s *service) stop(c *child, log io.Writer, status chan<- svc.Status) {
	const tick = time.Second
	pending := svc.Status{State: svc.StopPending, WaitHint: uint32((5 * tick).Milliseconds())}
	status <- pending

	if err := c.interrupt(); err != nil {
		logf(log, "cannot send CTRL_BREAK, killing the program: %v", err)
		return // closing the job kills it
	}
	deadline := time.After(s.cfg.stopTimeout())
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case err := <-c.done:
			logf(log, "stopped: %v", describeExit(err))
			return
		case <-deadline:
			logf(log, "still running after %s, killing the program", s.cfg.stopTimeout())
			return
		case <-ticker.C:
			pending.CheckPoint++
			status <- pending
		}
	}
}

func describeExit(err error) string {
	if err == nil {
		return "exit code 0"
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return fmt.Sprintf("exit code %#x", uint32(exit.ExitCode()))
	}
	return err.Error()
}
