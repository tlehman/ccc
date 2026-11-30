// ccc is a command line reader for the Catechism of the Catholic Church.
//
// The text of the Catechism is embedded in the binary (catechism.txt.gz),
// so ccc works offline, from any directory, and when compiled to
// WebAssembly (GOOS=wasip1) for the browser shell at tobilehman.com/shell/.
// The native build can regenerate that file from vatican.va with `ccc fetch`.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const usage = `usage: ccc N          print paragraph N, e.g. ccc 2765
       ccc N-M        print paragraphs N through M
       ccc begin      start reading at paragraph 1
       ccc next       advance to the next paragraph and print it
       ccc back       go back one paragraph and print it
       ccc here       print the paragraph at your current position
       ccc all        print every paragraph, one per line (try: ccc all | grep -i mercy)
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage + fetchUsage)
		return 0
	}
	if args[0] == "fetch" {
		return fetch(args[1:])
	}

	cat, err := load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ccc: %s\n", err)
		return 1
	}

	reRange := regexp.MustCompile(`^(\d+)(?:-(\d+))?$`)
	if m := reRange.FindStringSubmatch(args[0]); m != nil {
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[2] != "" {
			to, _ = strconv.Atoi(m[2])
		}
		if from < 1 || to > cat.last || from > to {
			fmt.Fprintf(os.Stderr, "ccc: paragraphs run from 1 to %d\n", cat.last)
			return 1
		}
		for n := from; n <= to; n++ {
			cat.print(n)
		}
		return 0
	}

	switch args[0] {
	case "all":
		for n := 1; n <= cat.last; n++ {
			cat.print(n)
		}
		return 0
	case "begin", "next", "back", "here":
		pos := readPosition()
		switch args[0] {
		case "begin":
			pos = 1
		case "next":
			pos++
		case "back":
			pos--
		}
		pos = max(1, min(pos, cat.last))
		if err := writePosition(pos); err != nil {
			fmt.Fprintf(os.Stderr, "ccc: saving position: %s\n", err)
		}
		cat.print(pos)
		return 0
	}

	fmt.Fprintf(os.Stderr, "ccc: unknown command %q\n%s", args[0], usage)
	return 2
}

// The reading position lives in ~/.ccc_pos so `ccc next` picks up where you
// left off.
func positionFile() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ccc_pos")
	}
	return filepath.Join(os.TempDir(), ".ccc_pos")
}

// readPosition returns the saved position, or 0 if there is none yet.
func readPosition() int {
	b, err := os.ReadFile(positionFile())
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return n
}

func writePosition(n int) error {
	return os.WriteFile(positionFile(), []byte(strconv.Itoa(n)+"\n"), 0644)
}
