// Command still turns one screen of a terminal into an SVG file. The letters that draw the
// graph become rectangles, because fonts disagree about how large those are.
//
//	LAGBOX_FRAME=en go test -count 1 -run Show -v ./internal/live | go run ./docs/demo/still 2 > docs/live.svg
package main

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	across, down = 8.4, 19.0 // the place of one letter
	margin       = 18.0
	size         = 14
	paper, ink   = "#1d1b18", "#d3ccbe"
)

var colours = map[string]string{"1": "#ffffff", "2": "#8f8778", "31": "#e5573f", "32": "#6fae57", "33": "#dba11c", "35": "#b377c8", "36": "#4fa9c7", "94": "#5e9fdc"}

func main() {
	which, _ := strconv.Atoi(os.Args[1]) // of the screens in the input, from 1
	var lines []string
	n := 1
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		line := strings.TrimRight(in.Text(), "\r")
		switch {
		case strings.HasPrefix(line, "=== RUN"):
		case strings.HasPrefix(line, "----------"):
			n++
		case n == which:
			lines = append(lines, line)
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	// Leave out most of the empty lines above the last one.
	if last := len(lines) - 1; last > 0 {
		for last > 2 && strings.TrimSpace(lines[last-1]) == "" && strings.TrimSpace(lines[last-2]) == "" {
			lines = append(lines[:last-1], lines[last])
			last--
		}
	}
	os.Stdout.WriteString(draw(lines))
}

func draw(lines []string) string {
	var out strings.Builder
	wide := 0
	for row, line := range lines {
		column, code := 0, ""
		for line != "" {
			if rest, ok := strings.CutPrefix(line, "\x1b["); ok {
				var after string
				code, after, _ = strings.Cut(rest, "m")
				line = after
				continue
			}
			text, rest, found := strings.Cut(line, "\x1b[")
			if line = ""; found {
				line = "\x1b[" + rest
			}
			run(&out, row, column, code, text)
			column += utf8.RuneCountInString(text)
		}
		wide = max(wide, column)
	}
	w, h := 2*margin+float64(wide)*across, 2*margin+float64(len(lines))*down
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img">
<title>lagbox live in a terminal</title>
<style>text{font:%dpx ui-monospace,"Cascadia Mono","SF Mono",Menlo,Consolas,"DejaVu Sans Mono",monospace;white-space:pre}</style>
<rect width="%.0f" height="%.0f" rx="6" fill="%s"/>
%s</svg>
`, w, h, w, h, size, w, h, paper, out.String())
}

// run draws text that has one colour.
func run(out *strings.Builder, row, column int, code, text string) {
	x := func(i int) float64 { return margin + float64(column+i)*across }
	top := margin + float64(row)*down
	colour := colours[code]
	if colour == "" {
		colour = ink
	}
	if code == "7" {
		fmt.Fprintf(out, "<rect x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" fill=\"%s\"/>\n", x(0), top, float64(utf8.RuneCountInString(text))*across, down, ink)
		colour = paper
	}
	words, from := "", 0
	flush := func() {
		if strings.TrimSpace(words) != "" {
			begin := len(words) - len(strings.TrimLeft(words, " "))
			word := strings.TrimSpace(words)
			var escaped strings.Builder
			xml.EscapeText(&escaped, []byte(word))
			weight := ""
			if code == "1" {
				weight = ` font-weight="700"`
			}
			fmt.Fprintf(out, "<text x=\"%.1f\" y=\"%.1f\" textLength=\"%.1f\" fill=\"%s\"%s>%s</text>\n", x(from+begin), top+14, float64(utf8.RuneCountInString(word))*across, colour, weight, escaped.String())
		}
		words = ""
	}
	i := 0
	for _, r := range text {
		eighths, upper := strings.IndexRune("▁▂▃▄▅▆▇█", r), r == '▀'
		switch {
		case eighths >= 0 || upper:
			flush()
			high, y := down*float64(eighths/3+1)/8, top
			if upper {
				high = down / 2
			} else {
				y += down - high
			}
			fmt.Fprintf(out, "<rect x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" fill=\"%s\"/>\n", x(i), y, across+0.4, high, colour)
			from = i + 1
		default:
			if words == "" {
				from = i
			}
			words += string(r)
		}
		i++
	}
	flush()
}
