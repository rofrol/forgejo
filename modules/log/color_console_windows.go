// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package log

import (
	"os"

	"github.com/mattn/go-isatty"
)

func init() {
	// Services and redirected output are not terminals, so no ANSI escape sequences are written there.
	CanColorStdout = isatty.IsTerminal(os.Stdout.Fd())
	CanColorStderr = isatty.IsTerminal(os.Stderr.Fd())
}
