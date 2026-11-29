//go:build !linux

package voice

import "os/exec"

// dieWithParent: elsewhere the program ends with Stop (on quit).
func dieWithParent(*exec.Cmd) {}
