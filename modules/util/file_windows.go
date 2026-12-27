// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package util

import "os"

// ApplyUmask applies the mode to the file. Windows has no umask.
func ApplyUmask(f string, newMode os.FileMode) error {
	return os.Chmod(f, newMode)
}
