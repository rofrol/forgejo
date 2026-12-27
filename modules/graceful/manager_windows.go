// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package graceful

import (
	"context"
	"os"
	"os/signal"
	"runtime/pprof"
	"syscall"
	"time"

	"forgejo.org/modules/log"
	"forgejo.org/modules/process"
	"forgejo.org/modules/setting"
)

// There is no systemd on Windows.
func (g *Manager) notify(_ systemdNotifyMsg) {}

func (g *Manager) start() {
	// Now label this and all goroutines created by this goroutine with the gracefulLifecycle manager
	pprof.SetGoroutineLabels(g.managerCtx)
	defer pprof.SetGoroutineLabels(g.ctx)

	// Crash on panic in handleSignals is OK; should be no external data or circumstance to trigger such a panic.
	// nosemgrep: unsafe-goroutine
	go g.handleSignals(g.managerCtx)

	startupDone := make(chan struct{})
	// Currently in service startup; a crash on panic in this goroutine is a reasonable outcome.
	// nosemgrep: unsafe-goroutine
	go func() {
		defer func() {
			close(startupDone)
			closeProvidedListeners()
		}()
		// Wait for all servers to be created
		g.createServerCond.L.Lock()
		for {
			if g.createdServer >= numberOfServersToCreate {
				g.createServerCond.L.Unlock()
				return
			}
			select {
			case <-g.IsShutdown():
				g.createServerCond.L.Unlock()
				return
			default:
			}
			g.createServerCond.Wait()
		}
	}()
	if setting.StartupTimeout > 0 {
		// nosemgrep: unsafe-goroutine
		go func() {
			select {
			case <-startupDone:
				return
			case <-g.IsShutdown():
				g.createServerCond.Signal()
				return
			case <-time.After(setting.StartupTimeout):
				log.Error("Startup took too long! Shutting down")
				g.doShutdown()
			}
		}()
	}
}

func (g *Manager) handleSignals(ctx context.Context) {
	ctx, _, finished := process.GetManager().AddTypedContext(ctx, "Graceful: HandleSignals", process.SystemProcessType, true)
	defer finished()

	// Ctrl+C and Ctrl+Break are delivered as os.Interrupt.
	signalChannel := make(chan os.Signal, 1)
	signal.Notify(signalChannel, os.Interrupt, syscall.SIGTERM)

	pid := os.Getpid()
	for {
		select {
		case sig := <-signalChannel:
			log.Warn("PID %d. Received %v. Shutting down...", pid, sig)
			g.DoGracefulShutdown()
		case <-ctx.Done():
			log.Warn("PID: %d. Background context for manager closed - %v - Shutting down...", pid, ctx.Err())
			g.DoGracefulShutdown()
			return
		}
	}
}

// DoGracefulRestart shuts down; the service manager is responsible for starting the process again.
func (g *Manager) DoGracefulRestart() {
	log.Info("PID: %d. Restart is not supported on Windows. Shutting down...", os.Getpid())
	g.doShutdown()
}
