// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const maxLogSize = 10 << 20

var procAllocConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole")

// child is the running program. Everything it starts is in the job, so nothing outlives the wrapper.
type child struct {
	cmd  *exec.Cmd
	job  windows.Handle
	done chan error // receives the result of Wait once
}

// openLog opens the log for appending, first moving a large one aside to <path>.1.
func openLog(path string) (*os.File, error) {
	if st, err := os.Stat(path); err == nil && st.Size() > maxLogSize {
		if err := os.Rename(path, path+".1"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func startChild(cfg *Config, log *os.File) (*child, error) {
	// CTRL_BREAK only reaches processes on the sender's console, and a service starts without one.
	if r, _, err := procAllocConsole.Call(); r == 0 && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// ERROR_ACCESS_DENIED means there is a console already.
		return nil, fmt.Errorf("AllocConsole: %w", err)
	}

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateJobObject: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("SetInformationJobObject: %w", err)
	}

	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Dir = cfg.Dir
	cmd.Env = cfg.environ()
	cmd.Stdout = log
	cmd.Stderr = log
	// The new group makes the child's process id a target for CTRL_BREAK that leaves the wrapper out.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}

	c := &child{cmd: cmd, job: job, done: make(chan error, 1)}
	if err := c.assignToJob(); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		c.close()
		return nil, err
	}
	go func() { c.done <- cmd.Wait() }()
	return c, nil
}

func (c *child) assignToJob() error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.cmd.Process.Pid))
	if err != nil {
		return fmt.Errorf("OpenProcess: %w", err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	if err := windows.AssignProcessToJobObject(c.job, h); err != nil {
		return fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	return nil
}

// interrupt asks the program to shut down.
func (c *child) interrupt() error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.cmd.Process.Pid))
}

// close kills whatever is left in the job.
func (c *child) close() {
	_ = windows.CloseHandle(c.job)
}
