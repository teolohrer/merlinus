//go:build windows

package youtube

import (
	"os/exec"
	"syscall"
)

// masquerConsole : sans cela, chaque appel a yt-dlp ouvrirait une fenetre de
// console depuis l'application graphique.
func masquerConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
