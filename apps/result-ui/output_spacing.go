package resultui

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/vinta/pangu/v4"
)

// Keep presentation separate from the model history. The view and its actions
// can request the same text on every frame, including while a reply streams.
type outputSpacing struct {
	raw, formatted string
	streaming      bool
}

func (c *outputSpacing) display(raw string, streaming bool) string {
	if raw != c.raw || c.streaming != streaming {
		c.raw, c.streaming, c.formatted = raw, streaming, spaceOutput(raw, streaming)
	}
	return c.formatted
}

// Follow OneSub's AutoSpace rule: project only Pangu's inserted spaces back
// onto source bytes. Markdown delimiters, destinations and code stay intact.
func spaceOutput(raw string, streaming bool) string {
	if strings.IndexFunc(raw, func(r rune) bool { return r >= 0x2e80 }) < 0 {
		return raw
	}
	doc := parser.Parse(raw)
	doc.SetStreaming(streaming)
	var out strings.Builder
	at := 0
	for b := 1; b < doc.Len(); b++ {
		var line outputLine
		in := doc.Inlines(b)
		line.collect(raw, in, 0, len(in))
		for _, pos := range line.gaps() {
			if pos <= at || pos >= len(raw) {
				continue
			}
			out.WriteString(raw[at:pos])
			out.WriteByte(' ')
			at = pos
		}
	}
	if at == 0 {
		return raw
	}
	out.WriteString(raw[at:])
	return out.String()
}

type outputChar struct {
	r     rune
	start int
}

type outputLine []outputChar

func (line *outputLine) collect(raw string, in []parser.Inline, start, end int) {
	for i := start; i < end; {
		part := in[i]
		switch part.Kind {
		case parser.Text:
			for pos := part.Start; pos < part.End; {
				rest := raw[pos:part.End]
				r, n := utf8.DecodeRuneInString(rest)
				if r == '&' {
					if end := strings.IndexByte(rest[:min(len(rest), 34)], ';'); end > 0 {
						entity := rest[:end+1]
						if decoded := html.UnescapeString(entity); decoded != entity {
							r, _ = utf8.DecodeRuneInString(decoded)
							n = len(entity)
						}
					}
				} else if r == '\\' && len(rest) > 1 && rest[1] < 128 && unicode.IsPunct(rune(rest[1])) {
					r, n = rune(rest[1]), 2
				}
				if r == '<' || r == '>' {
					r = '='
				}
				*line = append(*line, outputChar{r, pos})
				pos += n
			}
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Link:
			if part.Kind == parser.Link {
				// A shortcut or collapsed reference reuses its label as the key.
				// Full references have a separate key outside the child inlines.
				source := raw[part.Start:part.End]
				key := strings.LastIndex(source, "][")
				if part.Auto || (!part.Pending && !strings.HasSuffix(source, ")") && (key < 0 || key+3 == len(source))) {
					*line = append(*line, outputChar{'A', part.Start})
					break
				}
			}
			first := len(*line)
			line.collect(raw, in, i+1, part.Next)
			if first < len(*line) {
				(*line)[first].start = part.Start
			}
		case parser.Code, parser.Math, parser.Mention, parser.Reference:
			*line = append(*line, outputChar{'A', part.Start})
		default:
			*line = append(*line, outputChar{'\n', part.Start})
		}
		i = part.Next
	}
}

func (line outputLine) gaps() []int {
	if len(line) < 2 {
		return nil
	}
	var visible strings.Builder
	for _, c := range line {
		visible.WriteRune(c.r)
	}
	var gaps []int
	i, space := 0, false
	for _, r := range pangu.SpaceText(visible.String()) {
		if r == ' ' {
			space = true
			continue
		}
		for i < len(line) && line[i].r == ' ' {
			i++
		}
		if i >= len(line) {
			return nil
		}
		ch := line[i]
		if ch.r != r && !(r == '：' && ch.r == ':') && !(r == '・' && strings.ContainsRune("·•‧", ch.r)) {
			return nil
		}
		if space && i > 0 && !unicode.IsSpace(line[i-1].r) && !unicode.IsSpace(ch.r) {
			gaps = append(gaps, ch.start)
		}
		i++
		space = false
	}
	for i < len(line) && line[i].r == ' ' {
		i++
	}
	if i != len(line) {
		return nil
	}
	return gaps
}
