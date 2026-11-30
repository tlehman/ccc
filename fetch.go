//go:build !wasip1

package main

// `ccc fetch` walks the English Catechism on vatican.va page by page,
// following each page's "Next" link, and prints every numbered paragraph as
// "NUMBER\tTEXT". Pages are cached under the user cache dir so a second run
// does not hit the network.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"
)

const fetchUsage = `       ccc fetch      crawl vatican.va and print "N<TAB>text" lines (regenerates the embedded text)
`

// The first page of the Catechism in English.
const firstPage = "https://www.vatican.va/archive/ENG0015/__P2.HTM"

func fetch(args []string) int {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	cacheDir = filepath.Join(cacheDir, "ccc")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "ccc: %s\n", err)
		return 1
	}

	paragraphs := map[int]string{}
	pages := 0
	for page := firstPage; page != ""; pages++ {
		body, err := getCached(cacheDir, page)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ccc: %s\n", err)
			return 1
		}
		// A <br> sometimes separates two numbered paragraphs inside one <p>,
		// so keep it as a marker to split on.
		body = reBr.ReplaceAll(body, []byte(brMark))
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
		if err != nil {
			fmt.Fprintf(os.Stderr, "ccc: parsing %s: %s\n", page, err)
			return 1
		}
		var blocks []block
		doc.Find("p").Each(func(_ int, s *goquery.Selection) {
			for i, text := range strings.Split(s.Text(), brMark) {
				blocks = append(blocks, block{text, i > 0})
			}
		})
		for n, text := range parseBlocks(blocks) {
			if _, seen := paragraphs[n]; !seen {
				paragraphs[n] = text
			}
		}
		page = nextPage(doc, page)
	}
	fmt.Fprintf(os.Stderr, "ccc: %d pages, %d paragraphs\n", pages, len(paragraphs))

	nums := make([]int, 0, len(paragraphs))
	for n := range paragraphs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		fmt.Printf("%d\t%s\n", n, paragraphs[n])
	}
	return 0
}

const brMark = "\x1e"

var (
	reBr    = regexp.MustCompile(`(?i)<br\s*/?>`)
	reSpace = regexp.MustCompile(`\s+`)
	reNum   = regexp.MustCompile(`^(\d+)\s+(.*)$`)
	// "... the Decalogue. 2077 The gift ..." where the source HTML runs one
	// paragraph into the next without a break.
	reInline = regexp.MustCompile(`[.?!:"] (\d+) [A-Z"]`)
	// Section headings: "I. THE ...", "ARTICLE 3", "IN BRIEF", or all caps.
	reHeading = regexp.MustCompile(`^([IVXL]+\.|ARTICLE|Article|PARAGRAPH|Paragraph|IN BRIEF|In Brief|CHAPTER|Chapter|SECTION|Section|PART|Part)\b`)
)

// A block is the text of a <p>, or of one <br>-separated line of it.
type block struct {
	text    string
	afterBr bool // lines after a <br> continue their <p>, never a heading
}

// parseBlocks turns the text of a page's <p> elements into numbered
// paragraphs. A block that starts with a number opens a paragraph; a block
// without one (a quotation such as the Our Father in 2759, or the rest of a
// paragraph the HTML split in two) continues it; a heading closes it.
func parseBlocks(blocks []block) map[int]string {
	out := map[int]string{}
	cur := 0
	add := func(text string) {
		if cur != 0 {
			out[cur] = strings.TrimSpace(out[cur] + " " + text)
		}
	}
	for _, b := range blocks {
		text := strings.TrimSpace(reSpace.ReplaceAllString(b.text, " "))
		switch {
		case text == "":
		case reNum.MatchString(text):
			m := reNum.FindStringSubmatch(text)
			cur, _ = strconv.Atoi(m[1])
			out[cur] = ""
			add(m[2])
		case !b.afterBr && isHeading(text):
			cur = 0
		default:
			add(text)
		}
		// split "... end. 2077 The ..." into two paragraphs
		for cur != 0 {
			loc := reInline.FindStringSubmatchIndex(out[cur])
			if loc == nil {
				break
			}
			n, _ := strconv.Atoi(out[cur][loc[2]:loc[3]])
			if n != cur+1 {
				break
			}
			rest := out[cur][loc[3]+1:]
			out[cur] = out[cur][:loc[2]-1]
			cur = n
			out[cur] = rest
		}
	}
	return out
}

// Subheadings like "God chooses Abraham", "Who are they?" or "A hard
// battle. . ." have no markup of their own. What sets them apart from quoted
// text is that they are short and do not end like a sentence or a line of
// verse.
var (
	reSentenceEnd = regexp.MustCompile(`[.,;:]["')\]]*\d*$`)
	reEllipsis    = regexp.MustCompile(`\. \. \.["')]*\d*$`)
)

func isHeading(text string) bool {
	if reHeading.MatchString(text) || strings.ToUpper(text) == text {
		return true
	}
	// headings are short and capitalized; a lowercase start continues a
	// sentence the HTML broke across <p>s
	if len(text) >= 80 || unicode.IsLower([]rune(text)[0]) {
		return false
	}
	return !reSentenceEnd.MatchString(text) || reEllipsis.MatchString(text)
}

// nextPage resolves the page's "Next" link against its URL, or returns "".
func nextPage(doc *goquery.Document, page string) string {
	next := ""
	doc.Find("a").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if strings.TrimSpace(s.Text()) != "Next" {
			return true
		}
		href, _ := s.Attr("href")
		base, err1 := url.Parse(page)
		ref, err2 := url.Parse(href)
		if err1 == nil && err2 == nil {
			next = base.ResolveReference(ref).String()
		}
		return false
	})
	return next
}

func getCached(dir, page string) ([]byte, error) {
	u, err := url.Parse(page)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, strings.ReplaceAll(strings.Trim(u.Path, "/"), "/", "_"))
	if body, err := os.ReadFile(file); err == nil {
		return body, nil
	}
	res, err := http.Get(page)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", page, res.Status)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	return body, os.WriteFile(file, body, 0644)
}
