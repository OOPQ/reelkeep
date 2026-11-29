//go:build !windows

package main

import (
	"fmt"
	"os"
)

func showFatal(title, text string) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %s\n", title, text)
}
