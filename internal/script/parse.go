// Package script parses direction tags out of a performance script.
package script

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/suapapa/guppet/internal/cue"
)

// Tag is a direction marker placed in the spoken text.
type Tag struct {
	Name  string
	Arg   string
	Index int // rune offset in the sentence's spoken text
}

// Sentence is one spoken unit and the tags that belong to it.
type Sentence struct {
	Text string
	Tags []Tag
}

// Document is a parsed script.
type Document struct {
	Spoken    string
	Sentences []Sentence
}

// Parse extracts [name] and [name:arg] tags and splits spoken sentences.
func Parse(src string) (Document, error) {
	var (
		spoken    strings.Builder
		sentences []Sentence
		cur       Sentence
		curRunes  int
	)
	flush := func() {
		lead := len(cur.Text) - len(strings.TrimLeft(cur.Text, " \t\r\n"))
		leadRunes := utf8.RuneCountInString(cur.Text[:lead])
		cur.Text = strings.TrimSpace(cur.Text)
		for i := range cur.Tags {
			cur.Tags[i].Index -= leadRunes
			if cur.Tags[i].Index < 0 {
				cur.Tags[i].Index = 0
			}
		}
		if cur.Text == "" && len(cur.Tags) == 0 {
			cur = Sentence{}
			curRunes = 0
			return
		}
		if cur.Text == "" && len(sentences) > 0 {
			prev := &sentences[len(sentences)-1]
			base := utf8.RuneCountInString(prev.Text)
			for _, tag := range cur.Tags {
				tag.Index = base
				prev.Tags = append(prev.Tags, tag)
			}
			cur = Sentence{}
			curRunes = 0
			return
		}
		sentences = append(sentences, cur)
		cur = Sentence{}
		curRunes = 0
	}

	runes := []rune(src)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '[' {
			end := -1
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == ']' {
					end = j
					break
				}
				if runes[j] == '[' || runes[j] == '\n' {
					break
				}
			}
			if end < 0 {
				return Document{}, fmt.Errorf("unclosed tag at character %d", i)
			}
			body := strings.TrimSpace(string(runes[i+1 : end]))
			name, arg, _ := strings.Cut(body, ":")
			name = strings.TrimSpace(strings.ToLower(name))
			arg = strings.TrimSpace(arg)
			if name == "" {
				return Document{}, fmt.Errorf("empty tag")
			}
			if !cue.KnownExpression(name) && !cue.KnownMotion(name) && name != "look" {
				return Document{}, fmt.Errorf("unknown tag [%s]", name)
			}
			if name == "talk" {
				return Document{}, fmt.Errorf("tag [talk] is reserved for procedural speech and is not used during lip sync")
			}
			cur.Tags = append(cur.Tags, Tag{Name: name, Arg: arg, Index: utf8.RuneCountInString(cur.Text)})
			i = end
			continue
		}
		cur.Text += string(runes[i])
		spoken.WriteRune(runes[i])
		if !unicode.IsSpace(runes[i]) || curRunes > 0 {
			curRunes++
		} else if strings.TrimSpace(cur.Text) != "" {
			curRunes++
		}
		if isSentenceEnd(runes[i]) {
			flush()
		}
	}
	flush()
	return Document{Spoken: collapseSpace(spoken.String()), Sentences: sentences}, nil
}

func isSentenceEnd(r rune) bool {
	switch r {
	case '.', '!', '?', '。', '！', '？', '\n':
		return true
	}
	return false
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// SpokenText returns the script with direction tags removed.
func SpokenText(src string) (string, error) {
	doc, err := Parse(src)
	if err != nil {
		return "", err
	}
	return doc.Spoken, nil
}
