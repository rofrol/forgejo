// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// TestMain doubles as the program under the wrapper.
func TestMain(m *testing.M) {
	switch os.Getenv("WRAPPER_TEST_CHILD") {
	case "graceful":
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		fmt.Println("ready")
		<-c
		fmt.Println("graceful exit")
		os.Exit(0)
	case "stubborn":
		signal.Notify(make(chan os.Signal, 1), os.Interrupt) // received and disregarded
		fmt.Println("ready")
		time.Sleep(time.Minute)
		os.Exit(0)
	case "exit":
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type result struct {
	specific bool
	code     uint32
}

func startService(t *testing.T, mode string, timeout int) (chan svc.ChangeRequest, chan result, string) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	logPath := filepath.Join(t.TempDir(), "out.log")
	s := &service{&Config{
		Name: "test", Command: exe, Dir: t.TempDir(), Log: logPath, StopTimeoutSeconds: timeout,
		Env: map[string]string{"WRAPPER_TEST_CHILD": mode},
	}}
	requests := make(chan svc.ChangeRequest)
	status := make(chan svc.Status, 100)
	results := make(chan result, 1)
	go func() {
		specific, code := s.Execute(nil, requests, status)
		results <- result{specific, code}
	}()
	return requests, results, logPath
}

func waitForLog(t *testing.T, path, text string) {
	t.Helper()
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(path)
		return strings.Contains(string(data), text)
	}, 10*time.Second, 50*time.Millisecond)
}

func TestStopIsGraceful(t *testing.T) {
	requests, results, log := startService(t, "graceful", 20)
	waitForLog(t, log, "ready")
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	assert.Equal(t, result{false, 0}, <-results)
	waitForLog(t, log, "graceful exit")
	waitForLog(t, log, "stopped: exit code 0")
}

func TestStopKillsAfterTimeout(t *testing.T) {
	requests, results, log := startService(t, "stubborn", 1)
	waitForLog(t, log, "ready")
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	assert.Equal(t, result{false, 0}, <-results)
	waitForLog(t, log, "killing the program")
}

func TestUnexpectedExitIsFailure(t *testing.T) {
	_, results, log := startService(t, "exit", 20)
	assert.Equal(t, result{true, exitChildExited}, <-results)
	waitForLog(t, log, "ended without a stop request")
}

// A service starts without a console, which CTRL_BREAK needs.
func TestStopWithoutConsole(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(exe, "-test.run=^TestStopIsGraceful$", "-test.v")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Contains(t, string(out), "--- PASS: TestStopIsGraceful")
}
