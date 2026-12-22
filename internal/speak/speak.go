// Package speak gives the answers in the language of the person who asks.
//
// The rules of diagnose are written in English. A language is a list of its sentences
// with their translation, so that a new language needs no change anywhere else. A test
// goes through everything that lagbox can say and fails when a sentence is missing.
package speak

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/alzmqp00/lagbox/internal/diagnose"
)

// Language is a list of translations. The zero value is English.
type Language struct {
	name      string
	sentences []rule            // tried in this order
	again     string            // for "If it happens again, " before an advice
	names     map[string]string // programs that belong to the system, and what is measured
	values    []rule
	words     map[string]string // everything else, by its English text
}

type rule struct {
	english *regexp.Regexp
	other   string // with $1 and so on; a number after @ is a list of names
}

// Choose finds the language that somebody asked for, or the one of the system.
func Choose(asked string) (Language, error) {
	if asked == "" {
		asked = system()
		if strings.HasPrefix(strings.ToLower(asked), "zh") && traditional(asked) {
			return chinese, nil
		}
		return Language{}, nil
	}
	switch strings.ToLower(strings.ReplaceAll(asked, "_", "-")) {
	case "en", "english":
		return Language{}, nil
	case "zh-tw", "zh-hant", "zh-hk", "zh":
		return chinese, nil
	}
	return Language{}, fmt.Errorf("%q is not available; use en, zh-TW or system", asked)
}

func traditional(tag string) bool {
	tag = strings.ToLower(tag)
	return strings.Contains(tag, "tw") || strings.Contains(tag, "hk") || strings.Contains(tag, "mo") || strings.Contains(tag, "hant")
}

// Is tells whether this is the language with that name.
func (l Language) Is(name string) bool { return l.name == name }

// Sentence translates one or more sentences of a verdict.
func (l Language) Sentence(text string) string {
	if l.name == "" {
		return text
	}
	if rest, ok := strings.CutPrefix(text, "If it happens again, "); ok {
		return l.again + l.Sentence(strings.ToUpper(rest[:1])+rest[1:])
	}
	for _, r := range l.sentences {
		text = r.apply(text, l)
	}
	return text
}

// Fact translates a measurement.
func (l Language) Fact(f diagnose.Fact) diagnose.Fact {
	if l.name == "" {
		return f
	}
	f.Name = l.Name(f.Name)
	for _, r := range l.values {
		f.Value, f.Normal = r.apply(f.Value, l), r.apply(f.Normal, l)
	}
	return f
}

// Name translates the names that are not names of products.
func (l Language) Name(name string) string {
	if other, ok := l.names[name]; ok {
		return other
	}
	return name
}

// Words translates a text of the program itself. It may be a format.
func (l Language) Words(english string) string {
	if other, ok := l.words[english]; ok {
		return other
	}
	return english
}

func (r rule) apply(text string, l Language) string {
	return r.english.ReplaceAllStringFunc(text, func(found string) string {
		parts := r.english.FindStringSubmatch(found)
		out := r.other
		for i := len(parts) - 1; i > 0; i-- {
			out = strings.ReplaceAll(out, fmt.Sprintf("@%d", i), l.list(parts[i]))
			out = strings.ReplaceAll(out, fmt.Sprintf("$%d", i), l.Name(parts[i]))
		}
		return out
	})
}

// list translates "A, B and C".
func (l Language) list(text string) string {
	names := strings.Split(strings.ReplaceAll(text, " and ", ", "), ", ")
	for i := range names {
		names[i] = l.Name(names[i])
	}
	return strings.Join(names, l.Words(", "))
}

func rules(pairs ...string) []rule {
	var out []rule
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, rule{regexp.MustCompile(pairs[i]), pairs[i+1]})
	}
	return out
}
