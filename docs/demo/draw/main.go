// Command draw turns the transcript of a session into a moving picture that needs no
// player: an SVG file with a few styles in it.
package main

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// A command and what it printed, with the seconds that it took.
type scene struct {
	command string
	waited  float64
	lines   []string
	note    string // what happened before it
}

const (
	width      = 800
	lineHeight = 23
	margin     = 34
	perLetter  = 0.085 // seconds
	reading    = 7.0
)

func main() {
	scenes := read()
	if len(scenes) != 3 {
		fmt.Fprintf(os.Stderr, "draw: %d commands in the transcript, not 3\n", len(scenes))
		os.Exit(1)
	}
	show := []scene{scenes[0], scenes[2]} // the one between them says that all is well again
	show[1].note = "The build is stopped, and everything is fine again. What was that?"
	os.Stdout.WriteString(draw(show))
}

// read understands lines such as "@ 45.1 $ lagbox back 10m" and "@ 48.2".
func read() []scene {
	var out []scene
	start := 0.0
	mark := regexp.MustCompile(`^@ ([\d.]+)(?: \$ (.*))?$`)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		line := strings.TrimRight(in.Text(), " \r")
		if m := mark.FindStringSubmatch(line); m != nil {
			var at float64
			fmt.Sscan(m[1], &at)
			if m[2] != "" {
				out, start = append(out, scene{command: strings.TrimSpace(m[2])}), at
			} else if len(out) > 0 {
				out[len(out)-1].waited = at - start
			}
			continue
		}
		if len(out) > 0 && !strings.HasPrefix(line, "@") {
			last := &out[len(out)-1]
			last.lines = append(last.lines, line)
		}
	}
	for i := range out {
		out[i].lines = trim(out[i].lines)
	}
	return out
}

func trim(lines []string) []string {
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type picture struct {
	body   strings.Builder
	styles strings.Builder
	n      int
	total  float64
}

// text draws one line that can be seen from one second to another.
func (p *picture) text(row int, class, words string, from, to float64) {
	p.n++
	visible := ""
	if class == "still" { // what is seen where nothing moves
		visible, class = " still", ""
	}
	fmt.Fprintf(&p.body, "<text class=\"%s%s t%d\" x=\"%d\" y=\"%d\">%s</text>\n", class, visible, p.n, margin, margin+14+row*lineHeight, words)
	fmt.Fprintf(&p.styles, "@keyframes k%d{0%%{opacity:0}%.2f%%{opacity:1}%.2f%%{opacity:0}}.t%d{animation-name:k%d}\n", p.n, 100*from/p.total, 100*min(to/p.total, 1), p.n, p.n)
}

func draw(scenes []scene) string {
	p := &picture{}
	for _, s := range scenes {
		p.total += 1.2 + float64(len(s.command))*perLetter + 0.3 + s.waited + reading
		if s.note != "" {
			p.total += 1.6
		}
	}
	now, rows := 0.0, 0
	for i, s := range scenes {
		first := i == 0
		end := now + 1.2 + float64(len(s.command))*perLetter + 0.3 + s.waited + reading
		row := 0
		if s.note != "" {
			end += 1.6
			p.text(row, "faint", escape(s.note), now, end)
			row += 2
			now += 1.6
		}
		// The command is typed letter by letter, with the cursor behind it.
		const prompt = `<tspan class="mark">$</tspan> `
		const cursor = `<tspan class="mark">█</tspan>`
		p.text(row, "", prompt+cursor, now, now+1.2)
		now += 1.2
		for k := 1; k < len(s.command); k++ {
			p.text(row, "", prompt+escape(s.command[:k])+cursor, now, now+perLetter)
			now += perLetter
		}
		p.text(row, still(first), prompt+escape(s.command), now, end)
		now += perLetter + 0.3
		row += 2
		if s.waited > 1 {
			p.text(row, "faint", fmt.Sprintf("  Looking at this computer for %.0f seconds", s.waited), now, now+s.waited)
		}
		now += s.waited
		bold := 0
		if regexp.MustCompile(`^  \d\d:\d\d, for `).MatchString(s.lines[0]) {
			bold = 2 // the time comes first
		}
		for k, line := range s.lines {
			words := escape(line)
			if at := strings.Index(words, "normal: "); at > 0 {
				words = words[:at] + `<tspan class="faint">` + words[at:] + `</tspan>`
			}
			if k == bold {
				words = `<tspan class="bold">` + words + `</tspan>`
			}
			if line != "" {
				p.text(row, still(first), words, now, end)
			}
			row++
		}
		rows = max(rows, row)
		now = end
	}
	height := 2*margin + rows*lineHeight
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img">
<title>lagbox names the program that filled the memory, while it happens and afterwards</title>
<style>
rect{fill:#1d1b18}
text{fill:#d3ccbe;font:16px ui-monospace,"Cascadia Mono","SF Mono",Menlo,Consolas,"DejaVu Sans Mono",monospace;white-space:pre;opacity:0;animation:%.2fs step-end infinite}
.faint{fill:#8f8778}.bold{font-weight:700;fill:#ffffff}.mark{fill:#ff5a1f}
%s@media (prefers-reduced-motion:reduce){text{animation:none}.still{opacity:1}}
</style>
<rect width="%d" height="%d" rx="6"/>
%s</svg>
`, width, height, width, height, p.total, p.styles.String(), width, height, p.body.String())
}

func still(yes bool) string {
	if yes {
		return "still"
	}
	return ""
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
