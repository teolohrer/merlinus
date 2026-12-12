//go:build !windows

package youtube

import "os/exec"

func masquerConsole(*exec.Cmd) {}
