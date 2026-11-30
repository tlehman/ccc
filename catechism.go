package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

// catechism.txt.gz holds one paragraph per line, "NUMBER\tTEXT", sorted by
// number. Regenerate it with `make catechism.txt.gz`.
//
//go:embed catechism.txt.gz
var catechismGz []byte

type catechism struct {
	paragraphs map[int]string
	last       int
}

func load() (*catechism, error) {
	zr, err := gzip.NewReader(bytes.NewReader(catechismGz))
	if err != nil {
		return nil, fmt.Errorf("reading embedded catechism: %w", err)
	}
	c := &catechism{paragraphs: make(map[int]string, 2865)}
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		num, text, ok := strings.Cut(sc.Text(), "\t")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		c.paragraphs[n] = text
		c.last = max(c.last, n)
	}
	return c, sc.Err()
}

func (c *catechism) print(n int) {
	if text, ok := c.paragraphs[n]; ok {
		fmt.Printf("%d %s\n", n, text)
	}
}
