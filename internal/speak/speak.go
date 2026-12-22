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
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/alzmqp00/lagbox/internal/diagnose"
)

// Language is a list of translations. The zero value is English.
type Language struct {
	name      string            // the tag, such as "zh-TW"
	own       string            // what its speakers call it
	usage     string            // the help of the program
	latin     bool              // it is written with the same letters as English
	sentences []rule            // tried in this order
	again     string            // for "If it happens again, " before an advice
	small     bool              // what follows it begins with a small letter
	and       string            // between the last two of a list, with its spaces; empty means the same as between the others
	names     map[string]string // programs that belong to the system, and what is measured
	articles  map[string]string // the same programs in the middle of a sentence, for *1 in a rule
	article   string            // for all other programs, for *1 in a rule
	values    []rule
	words     map[string]string // everything else, by its English text

	comma   bool   // it writes 1,5 and not 1.5
	percent string // what it puts between a number and the percent sign
	bytes   bool   // it writes Go, Mo and Ko
}

type rule struct {
	english func() *regexp.Regexp // made when it is needed: all languages together take 12 MB
	other   string                // with $1 and so on; *1 is a name with its article, and @1 is a list of names
}

// languages are the translations. Every file of a language adds its own.
var languages = map[string]*Language{}

func add(l *Language) { languages[l.name] = l }

// order is the order in a menu.
var order = []string{"en", "zh-TW", "zh-CN", "ja", "ko", "de", "fr", "es", "pt-BR"}

// Name is a language that can be chosen.
type Name struct{ Tag, Own string }

// Languages returns all that are there, English first.
func Languages() []Name {
	var out []Name
	for _, tag := range order {
		if l := languages[tag]; l != nil {
			out = append(out, Name{tag, l.own})
		} else if tag == "en" {
			out = append(out, Name{tag, "English"})
		}
	}
	return out
}

// Choose finds the language that somebody asked for, or the one of the system.
func Choose(asked string) (Language, error) {
	if asked == "" {
		l, _ := find(system())
		return l, nil
	}
	if l, ok := find(asked); ok {
		return l, nil
	}
	var tags []string
	for _, n := range Languages() {
		tags = append(tags, n.Tag)
	}
	return Language{}, fmt.Errorf("%q is not available; use %s or system", asked, strings.Join(tags, ", "))
}

// find understands the tags of all systems: zh_TW.UTF-8, zh-Hant-HK, de-AT, pt.
func find(tag string) (Language, bool) {
	tag, _, _ = strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), ".")
	first, rest, _ := strings.Cut(tag, "-")
	switch first {
	case "en", "english":
		return Language{}, true
	case "zh":
		tag = "zh-CN"
		if traditional(rest) || rest == "" {
			tag = "zh-TW"
		}
	case "pt":
		tag = "pt-BR"
	default:
		tag = first
	}
	if l := languages[tag]; l != nil {
		return *l, true
	}
	return Language{}, false
}

func traditional(region string) bool {
	for _, sign := range []string{"tw", "hk", "mo", "hant"} {
		if strings.Contains(region, sign) {
			return true
		}
	}
	return false
}

// Usage is the help of the program. It has one %s, for the folder of the record.
func (l Language) Usage() string {
	if l.usage != "" {
		return l.usage
	}
	return usage
}

// Is tells whether this is the language with that name.
func (l Language) Is(name string) bool { return l.name == name }

// Sentence translates one or more sentences of a verdict.
func (l Language) Sentence(text string) string {
	if l.name == "" {
		return text
	}
	if rest, ok := strings.CutPrefix(text, "If it happens again, "); ok {
		advice := l.Sentence(strings.ToUpper(rest[:1]) + rest[1:])
		if l.small {
			first, size := utf8.DecodeRuneInString(advice)
			advice = string(unicode.ToLower(first)) + advice[size:]
		}
		return l.again + advice
	}
	for _, r := range l.sentences {
		text = r.apply(text, l)
	}
	return l.Numbers(text)
}

var (
	pointed = regexp.MustCompile(`[\p{L}\p{N}_.]*\d\.\d[\p{L}\p{N}_.]*`)
	decimal = regexp.MustCompile(`^\d+\.\d+$`)
	percent = regexp.MustCompile(`(\d)%`)
	bytes   = regexp.MustCompile(`(\d )([KMG])B`)
)

// Numbers writes the numbers of a text the way this language does.
func (l Language) Numbers(text string) string {
	if l.comma {
		text = pointed.ReplaceAllStringFunc(text, func(found string) string {
			if !decimal.MatchString(found) { // a version, or a part of a name
				return found
			}
			return strings.Replace(found, ".", ",", 1)
		})
	}
	if l.percent != "" {
		text = percent.ReplaceAllString(text, "$1"+l.percent+"%")
	}
	if l.bytes {
		text = bytes.ReplaceAllString(text, "${1}${2}o")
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
	f.Value, f.Normal = l.Numbers(f.Value), l.Numbers(f.Normal)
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
	english := r.english()
	return english.ReplaceAllStringFunc(text, func(found string) string {
		parts := english.FindStringSubmatch(found)
		var put []string // all in one go, because a name can contain a dollar sign as well
		for i := len(parts) - 1; i > 0; i-- {
			put = append(put, fmt.Sprintf("@%d", i), l.list(parts[i]), fmt.Sprintf("*%d", i), l.called(parts[i]), fmt.Sprintf("$%d", i), l.Name(parts[i]))
		}
		out := strings.NewReplacer(put...).Replace(r.other)
		if strings.HasPrefix(r.other, "*") && l.called(parts[1]) != l.Name(parts[1]) { // it begins with an article
			first, size := utf8.DecodeRuneInString(out)
			out = string(unicode.ToUpper(first)) + out[size:]
		}
		return out
	})
}

// called is a name as it stands in a sentence. Many languages do not say "antivirus does
// something", but "the antivirus does something".
func (l Language) called(name string) string {
	if other, ok := l.articles[name]; ok {
		return other
	}
	if _, ok := l.names[name]; ok { // it needs none, or it is no program
		return l.Name(name)
	}
	return l.article + name
}

// list translates "A, B and C".
func (l Language) list(text string) string {
	names := strings.Split(strings.ReplaceAll(text, " and ", ", "), ", ")
	for i := range names {
		names[i] = l.called(names[i])
	}
	if n := len(names) - 1; l.and != "" && n > 0 {
		return strings.Join(names[:n], l.Words(", ")) + l.and + names[n]
	}
	return strings.Join(names, l.Words(", "))
}

func rules(pairs ...string) []rule {
	var out []rule
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, rule{sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(pairs[i]) }), pairs[i+1]})
	}
	return out
}
