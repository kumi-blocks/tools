package errcatalog

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Definition struct {
	Code   string `yaml:"code"`
	Name   string `yaml:"name"`
	GoName string `yaml:"go_name"`
	Status int    `yaml:"status"`
	GRPC   int    `yaml:"grpc"`
	Title  string `yaml:"title"`
}

type Catalog struct {
	Source string       `yaml:"-"`
	Prefix string       `yaml:"prefix"`
	Errors []Definition `yaml:"errors"`
}

var (
	codePattern   = regexp.MustCompile(`^([A-Z][A-Z0-9]*)-([0-9]{4})$`)
	prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*$`)
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	goNamePattern = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

func Load(path string) (Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Catalog{}, err
	}
	return Parse(raw, DescribeSource(path))
}

func Parse(raw []byte, source string) (Catalog, error) {
	c := Catalog{Source: source}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", source, err)
	}
	if !prefixPattern.MatchString(c.Prefix) {
		return c, fmt.Errorf("%s: prefix must be upper case letters and digits, got %q", source, c.Prefix)
	}
	return c, nil
}

func DescribeSource(path string) string {
	if filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path)))
	}
	return filepath.ToSlash(filepath.Clean(path))
}

func (c Catalog) Block() string {
	return strings.ToLower(c.Prefix)
}

func ValidateAll(catalogs []Catalog) error {
	var problems []string
	prefixes := map[string]string{}
	for _, c := range catalogs {
		if other, ok := prefixes[c.Prefix]; ok {
			problems = append(problems, fmt.Sprintf("%s: prefix %s already used by %s", c.Source, c.Prefix, other))
		}
		prefixes[c.Prefix] = c.Source
		problems = append(problems, c.validate()...)
	}
	return JoinProblems(problems)
}

func (c Catalog) validate() []string {
	var problems []string
	codes, names, goNames := map[string]bool{}, map[string]bool{}, map[string]bool{}
	next := 0
	for _, d := range c.Errors {
		if problem := c.checkCode(d); problem != "" {
			problems = append(problems, problem)
			continue
		}
		if codes[d.Code] {
			problems = append(problems, c.Source+": "+d.Code+": duplicated code")
		} else {
			next++
			if want := FormatCode(c.Prefix, next); d.Code != want {
				problems = append(problems, c.Source+": "+d.Code+": out of sequence, expected "+want)
			}
		}
		if names[d.Name] || !namePattern.MatchString(d.Name) {
			problems = append(problems, c.Source+": "+d.Code+": name must be unique snake_case")
		}
		goName := d.ResolveGoName()
		if goNames[goName] || !goNamePattern.MatchString(goName) {
			problems = append(problems, c.Source+": "+d.Code+": go_name must be a unique exported identifier")
		}
		if d.Status < 400 || d.Status > 599 || d.GRPC < 1 || d.GRPC > 16 || d.Title == "" {
			problems = append(problems, c.Source+": "+d.Code+": invalid status, grpc code or title")
		}
		codes[d.Code], names[d.Name], goNames[goName] = true, true, true
	}
	return problems
}

func (c Catalog) checkCode(d Definition) string {
	if d.Code == "" {
		return fmt.Sprintf("%s: %s: no code yet, run make api-generate to assign the next %s-NNNN", c.Source, d.Name, c.Prefix)
	}
	match := codePattern.FindStringSubmatch(d.Code)
	if match == nil {
		return c.Source + ": " + d.Code + ": code must be <PREFIX>-<NNNN>"
	}
	if match[1] != c.Prefix {
		return fmt.Sprintf("%s: %s: prefix %s does not belong to this catalog, expected %s-NNNN", c.Source, d.Code, match[1], c.Prefix)
	}
	return ""
}

func CheckCompatibility(previous, current Catalog) error {
	var problems []string
	if previous.Prefix != current.Prefix {
		problems = append(problems, fmt.Sprintf("%s: prefix changed from %s to %s", current.Source, previous.Prefix, current.Prefix))
	}
	byCode := map[string]Definition{}
	for _, d := range current.Errors {
		byCode[d.Code] = d
	}
	for _, old := range previous.Errors {
		d, ok := byCode[old.Code]
		switch {
		case !ok:
			problems = append(problems, current.Source+": "+old.Code+": removed")
		case d.Name != old.Name || d.Status != old.Status || d.GRPC != old.GRPC:
			problems = append(problems, fmt.Sprintf("%s: %s: changed from %s/%d/%d to %s/%d/%d", current.Source,
				old.Code, old.Name, old.Status, old.GRPC, d.Name, d.Status, d.GRPC))
		case d.ResolveGoName() != old.ResolveGoName():
			problems = append(problems, fmt.Sprintf("%s: %s: go_name changed from %s to %s", current.Source,
				old.Code, old.ResolveGoName(), d.ResolveGoName()))
		}
	}
	return JoinProblems(problems)
}

func FindReferences(prefixes []string, raw []byte) []string {
	if len(prefixes) == 0 {
		return nil
	}
	reference := regexp.MustCompile(`\b(` + strings.Join(prefixes, "|") + `)-[0-9]{4}\b`)
	return reference.FindAllString(string(raw), -1)
}

func CheckReferences(catalogs []Catalog, globs []string) error {
	known := map[string]bool{}
	prefixes := make([]string, 0, len(catalogs))
	for _, c := range catalogs {
		prefixes = append(prefixes, c.Prefix)
		for _, d := range c.Errors {
			known[d.Code] = true
		}
	}
	var problems []string
	for _, glob := range globs {
		files, err := filepath.Glob(glob)
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("no files match %s", glob)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for _, code := range FindReferences(prefixes, raw) {
				if !known[code] {
					problems = append(problems, file+": unknown code "+code)
				}
			}
		}
	}
	return JoinProblems(problems)
}

func AssignCodes(raw []byte, source string) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", source, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("%s: expected a mapping with prefix and errors", source)
	}
	prefix := findValue(doc.Content[0], "prefix")
	entries := findValue(doc.Content[0], "errors")
	if prefix == nil || !prefixPattern.MatchString(prefix.Value) {
		return nil, nil, fmt.Errorf("%s: prefix must be upper case letters and digits", source)
	}
	if entries == nil || entries.Kind != yaml.SequenceNode {
		return raw, nil, nil
	}
	highest, missing, err := findMissingCodes(entries, prefix.Value, source)
	if err != nil {
		return nil, nil, err
	}
	if len(missing) == 0 {
		return raw, nil, nil
	}
	if highest+len(missing) > 9999 {
		return nil, nil, fmt.Errorf("%s: no free %s-NNNN left", source, prefix.Value)
	}
	lines := indexLines(raw)
	edits := make([]textEdit, 0, len(missing))
	assigned := make([]string, 0, len(missing))
	for i, entry := range missing {
		code := FormatCode(prefix.Value, highest+i+1)
		assigned = append(assigned, code+" "+describeEntry(entry))
		edit, err := buildCodeEdit(raw, entry, code, lines)
		if err != nil {
			return nil, nil, fmt.Errorf("%s:%d: %w", source, entry.Line, err)
		}
		edits = append(edits, edit)
	}
	return applyEdits(raw, edits), assigned, nil
}

func findMissingCodes(entries *yaml.Node, prefix, source string) (int, []*yaml.Node, error) {
	highest := 0
	var missing []*yaml.Node
	for _, entry := range entries.Content {
		if entry.Kind != yaml.MappingNode {
			return 0, nil, fmt.Errorf("%s:%d: each error must be a mapping", source, entry.Line)
		}
		code := findValue(entry, "code")
		if code == nil || code.Value == "" {
			missing = append(missing, entry)
			continue
		}
		if code.Kind != yaml.ScalarNode {
			return 0, nil, fmt.Errorf("%s:%d: code must be a string", source, code.Line)
		}
		if match := codePattern.FindStringSubmatch(code.Value); match != nil && match[1] == prefix {
			n, _ := strconv.Atoi(match[2])
			highest = max(highest, n)
		}
	}
	return highest, missing, nil
}

type textEdit struct {
	start, end int
	text       string
}

func buildCodeEdit(raw []byte, entry *yaml.Node, code string, lines []int) (textEdit, error) {
	if findValue(entry, "code") != nil {
		return textEdit{}, errors.New("empty code, leave the code key out and the generator assigns it")
	}
	if entry.Style&yaml.FlowStyle != 0 {
		at := offsetOf(lines, entry.Line, entry.Column) + 1
		for at < len(raw) && raw[at] == ' ' {
			at++
		}
		return textEdit{start: at, end: at, text: "code: " + code + ", "}, nil
	}
	if len(entry.Content) == 0 {
		return textEdit{}, errors.New("empty error entry")
	}
	first := entry.Content[0]
	at := offsetOf(lines, first.Line, first.Column)
	return textEdit{start: at, end: at, text: "code: " + code + "\n" + strings.Repeat(" ", first.Column-1)}, nil
}

func describeEntry(entry *yaml.Node) string {
	if name := findValue(entry, "name"); name != nil {
		return name.Value
	}
	return fmt.Sprintf("(line %d)", entry.Line)
}

func applyEdits(raw []byte, edits []textEdit) []byte {
	out := append([]byte(nil), raw...)
	for _, e := range slices.Backward(edits) {
		out = append(out[:e.start], append([]byte(e.text), out[e.end:]...)...)
	}
	return out
}

func indexLines(raw []byte) []int {
	starts := []int{0}
	for i, b := range raw {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func offsetOf(lines []int, line, column int) int {
	return lines[line-1] + column - 1
}

func findValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func FormatCode(prefix string, n int) string {
	return fmt.Sprintf("%s-%04d", prefix, n)
}

func JoinProblems(problems []string) error {
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("invalid error catalog:\n  %s", strings.Join(problems, "\n  "))
}

func ToPascalCase(name string) string {
	parts := strings.Split(name, "_")
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.ReplaceAll(strings.Join(parts, ""), "Grpc", "GRPC")
}

func (d Definition) ResolveGoName() string {
	if d.GoName != "" {
		return d.GoName
	}
	return ToPascalCase(d.Name)
}
