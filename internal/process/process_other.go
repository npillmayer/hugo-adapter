//go:build !darwin && !linux

package process

import (
	"fmt"
	"os/exec"
)

func prepareProcess(*exec.Cmd) error {
	return fmt.Errorf("process supervision currently requires Darwin or Linux")
}
func signalGroup(int, bool) error { return nil }
func groupExists(int) bool        { return false }
