//go:build !darwin && !linux

package workspace

import (
	"fmt"
	"os"
)

func lockFile(*os.File) error { return fmt.Errorf("managed writes currently require Darwin or Linux") }
