package codequality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The owner reads sentences written for them, never the project's own words
// for its parts (ADR-0081). InternalWord finds one of those words in what the
// window, the visitor page and the phone can show, and in the sentences the Go
// side writes for them.

// Phrase is text a person can read, and where it is written.
type Phrase struct {
	File string
	Line int
	Text string
}

// internalWord is a word for a part of ZeitBoard, or for how it is built, that
// says nothing to the person using it. A word with an everyday meaning too,
// such as "record" or "state", is not listed.
var internalWord = regexp.MustCompile(`(?i)\b(` + strings.Join([]string{
	`observations?`, `intervals?`, `episodes?`, `provenance`, `projections?`, `revisions?`, `canonical`, `payloads?`,
	`cursors?`, `pagination`, `queued?`, `snapshots?`, `append-only`, `tombstones?`, `erasures?`, `deterministic`,
	`heuristics?`, `estimators?`, `residuals?`, `IANA`, `civil`, `backend`, `enroll?(s|ed|ing|ment)?`, `endpoints?`,
	`contracts?`, `schemas?`, `local (store|storage|service)`, `desktop service`, `allow-?list(ed)?`, `fixtures?`,
	`synthetic`, `opaque`, `default-deny`, `trusted view`, `(waking|sleep) windows?`, `horizon`, `placements?`,
	`proposals?`, `context markers?`, `rhythm context`, `model fit`, `principal`, `executable`, `persist(s|ed|ence)?`,
	`artifacts?`, `invalid`, `suppress(ed|es|ion)?`, `materiali[sz]ed?`, `reconcil(e|ed|iation)`, `metadata`, `digest`,
	`hash(es)?`, `tokens?`, `TLS`, `loopback`, `DTO`, `classifications?`, `evidence`, `occurrences?`, `per cycle`, `predict(s|ed|ions?)?`,

	`cycle \d+`, `phase`, `bearer`, `null`, `undefined`,
}, "|") + `)\b`)

// knownPhrases use a listed word where the owner meets it: the secret their
// own server prints is called that in its setup, and what an imported file
// must hold is named as the file names it.
var knownPhrases = []string{"enrollment secret", `"observations"`, `"principal"`}

// InternalWord is the first internal word in text, or "".
func InternalWord(text string) string {
	for _, known := range knownPhrases {
		text = replaceFold(text, known)
	}
	return internalWord.FindString(text)
}

func replaceFold(text, phrase string) string {
	return regexp.MustCompile(`(?i)`+regexp.QuoteMeta(phrase)).ReplaceAllString(text, "")
}

// Phrases reads what a person can be shown from the files under root whose
// language it knows: Go, TypeScript, Kotlin and HTML templates. Tests and
// sample data are left out.
func Phrases(root string) ([]Phrase, error) {
	var phrases []Phrase
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && (skipped[name] && name != "frontend" || name == "dist" || name == "wailsjs" || name == "test" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.Contains(name, "_test.") || strings.Contains(name, ".test.") || strings.Contains(strings.ToLower(name), "fixture") {
			return nil
		}
		read, ok := readers[filepath.Ext(name)]
		if !ok {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := read(string(source))
		for _, phrase := range found {
			phrase.File = filepath.ToSlash(path)
			phrases = append(phrases, phrase)
		}
		return err
	})
	return phrases, err
}

var readers = map[string]func(string) ([]Phrase, error){
	".go":     goPhrases,
	".ts":     scriptPhrases,
	".tsx":    markupPhrases,
	".js":     scriptPhrases,
	".kt":     scriptPhrases,
	".gohtml": templatePhrases,
	".xml":    templatePhrases,
}

// goPhrases are a Go file's string literals that read as sentences. Go writes
// its log lines and wrapped errors as lowercase clauses, which the desktop
// never shows (ownerSentence, wailsBridge.ts), so only a sentence counts.
func goPhrases(source string) ([]Phrase, error) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", source, 0)
	if err != nil {
		return nil, err
	}
	var phrases []Phrase
	ast.Inspect(parsed, func(node ast.Node) bool {
		if _, ok := node.(*ast.ImportSpec); ok {
			return false
		}
		expression, ok := node.(ast.Expr)
		if !ok {
			return true
		}
		text, ok := literal(expression)
		if !ok {
			return true
		}
		if isSentence(text) {
			phrases = append(phrases, Phrase{Line: files.Position(node.Pos()).Line, Text: text})
		}
		return false
	})
	return phrases, nil
}

// literal is a string literal's text, or that of literals joined with "+",
// where anything between them that is not one reads as "…".
func literal(expression ast.Expr) (string, bool) {
	switch e := expression.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		text, err := strconv.Unquote(e.Value)
		return text, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, leftOK := literal(e.X)
		right, rightOK := literal(e.Y)
		if !leftOK && !rightOK {
			return "", false
		}
		if !leftOK {
			left = "…"
		}
		if !rightOK {
			right = "…"
		}
		return left + right, true
	}
	return "", false
}

var (
	sentenceStart = regexp.MustCompile(`^[A-Z0-9“"…%]`)
	sentenceEnd   = regexp.MustCompile(`[.!?…:]["”)]*$`)
	twoWords      = regexp.MustCompile(`[A-Za-z]{2,}[,;:]? [A-Za-z“]`)
)

func isSentence(text string) bool {
	text = strings.TrimSpace(text)
	return !statement.MatchString(text) && sentenceStart.MatchString(text) && sentenceEnd.MatchString(text) && twoWords.MatchString(text)
}

var (
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineComment  = regexp.MustCompile(`(?m)(^|[\s;{(,])//[^\n]*`)
	quoted       = regexp.MustCompile("\"((?:[^\"\\\\\n]|\\\\.)*)\"|`((?:[^`\\\\]|\\\\.)*)`")
	betweenTags  = regexp.MustCompile(`>([^<>{}]*[A-Za-z]{2}[^<>{}]*)[<{]|\}([^<>{}=;()]*[A-Za-z]{2}[^<>{}=;()]*)[<{]`)
	// What the pattern above also finds between "<" and ">" in code: generics,
	// arrows and comparisons.
	codeText     = regexp.MustCompile(`=>|&&|\|\||===|!==| = |\?\.|\w\(|\w\.\w|\);|^[)(;\]]|\b(const|return|case|function)\b`)
	filledIn     = regexp.MustCompile(`\$\{[^{}]*\}|\$\w+`)
	statement    = regexp.MustCompile(`^(SELECT|INSERT|UPDATE|DELETE|WITH|CREATE|ALTER|DROP|PRAGMA) `)
	templateCode = regexp.MustCompile(`(?s)\{\{.*?\}\}|<style.*?</style>|<script.*?</script>|<!--.*?-->`)
	attribute    = regexp.MustCompile(`\b(?:aria-label|title|alt|placeholder)="([^"]*)"`)
	tag          = regexp.MustCompile(`(?s)<[^>]*>`)
)

// blank replaces what a pattern finds with as many line breaks as it spans,
// so what follows keeps its line number.
func blank(pattern *regexp.Regexp, source string) string {
	return pattern.ReplaceAllStringFunc(source, func(found string) string {
		return " " + strings.Repeat("\n", strings.Count(found, "\n"))
	})
}

// scriptPhrases are the quoted strings of a TypeScript, JavaScript or Kotlin
// file that begin as text does and hold more than one word: a label as well as
// a sentence.
func scriptPhrases(source string) ([]Phrase, error) {
	source = blank(lineComment, blank(blockComment, source))
	var phrases []Phrase
	for _, at := range quoted.FindAllStringSubmatchIndex(source, -1) {
		from, to := at[2], at[3]
		if from < 0 {
			from, to = at[4], at[5]
		}
		// "Deleted ${title}." is read with its value left open.
		text := strings.TrimSpace(filledIn.ReplaceAllString(source[from:to], "…"))
		if !statement.MatchString(text) && sentenceStart.MatchString(text) && twoWords.MatchString(text) {
			phrases = append(phrases, Phrase{Line: 1 + strings.Count(source[:from], "\n"), Text: text})
		}
	}
	return phrases, nil
}

// markupPhrases are a component's quoted strings and the text between its tags.
func markupPhrases(source string) ([]Phrase, error) {
	phrases, err := scriptPhrases(source)
	source = blank(lineComment, blank(blockComment, source))
	for _, at := range betweenTags.FindAllStringSubmatchIndex(source, -1) {
		from, to := at[2], at[3]
		if from < 0 {
			from, to = at[4], at[5]
		}
		text := strings.Join(strings.Fields(source[from:to]), " ")
		if codeText.MatchString(text) {
			continue
		}
		phrases = append(phrases, Phrase{Line: 1 + strings.Count(source[:from], "\n"), Text: text})

	}
	return phrases, err
}

// templatePhrases are an HTML template's text, line by line, and what its
// attributes say aloud.
func templatePhrases(source string) ([]Phrase, error) {
	source = blank(templateCode, source)
	var phrases []Phrase
	for _, at := range attribute.FindAllStringSubmatchIndex(source, -1) {
		phrases = append(phrases, Phrase{Line: 1 + strings.Count(source[:at[2]], "\n"), Text: source[at[2]:at[3]]})
	}
	for index, line := range strings.Split(blank(tag, source), "\n") {
		if text := strings.TrimSpace(line); text != "" {
			phrases = append(phrases, Phrase{Line: index + 1, Text: text})
		}
	}
	return phrases, nil
}
