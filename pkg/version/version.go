// SPDX-License-Identifier: BSD-3-Clause

package version

var Version = "v20261224.1748"

var Commit = ""

func String() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
