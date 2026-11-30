//go:build wasip1

package main

import (
	"fmt"
	"os"
)

// The WebAssembly build has no network, so it only reads the embedded text.
const fetchUsage = ""

func fetch(args []string) int {
	fmt.Fprintln(os.Stderr, "ccc: fetch is not available in the WebAssembly build")
	return 1
}
