// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package graceful

import "errors"

// KillParent does nothing: in-place restart, and therefore a parent process, does not exist on Windows.
func KillParent() {}

// RestartProcess is not supported on Windows. Restart the service instead.
func RestartProcess() (int, error) {
	return 0, errors.New("graceful restart is not supported on Windows")
}
