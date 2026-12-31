// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package process

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exit code given to processes terminated by cancellation, so that it can be told apart from a regular failure.
const cancelledExitCode = 0xF0F0

// SetupCancellableCommand configures an [exec.Cmd] so that its Cancel function terminates the process and all of its
// descendants. Windows has no SIGTERM equivalent for processes without a console, so there is no grace period.
// Note that `SysProcAttr` and `Cancel` on the provided command are overwritten.
func SetupCancellableCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Cancel = func() error {
		return terminateTree(uint32(cmd.Process.Pid))
	}
}

// IsErrCancellableCommandCancellation checks if an error from running a command was caused by context cancellation.
func IsErrCancellableCommandCancellation(err error) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	var exitError *exec.ExitError
	return errors.As(err, &exitError) && uint32(exitError.ExitCode()) == cancelledExitCode
}

func terminateTree(root uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)

	children := map[uint32][]uint32{}
	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}

	tree := []uint32{root}
	seen := map[uint32]bool{root: true}
	for i := 0; i < len(tree); i++ {
		for _, child := range children[tree[i]] {
			if !seen[child] {
				seen[child] = true
				tree = append(tree, child)
			}
		}
	}

	var rootErr error
	for _, pid := range tree {
		handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err == nil {
			err = windows.TerminateProcess(handle, cancelledExitCode)
			_ = windows.CloseHandle(handle)
		}
		if pid == root {
			rootErr = err
		}
	}
	// ERROR_INVALID_PARAMETER: the process no longer exists.
	if errors.Is(rootErr, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	return rootErr
}
