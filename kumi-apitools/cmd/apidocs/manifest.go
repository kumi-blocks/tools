package main

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type manifest struct {
	Product product `yaml:"product"`
	Blocks  []block `yaml:"blocks"`
}

type product struct {
	Title       string    `yaml:"title"`
	Version     string    `yaml:"version"`
	Description string    `yaml:"description"`
	Servers     yaml.Node `yaml:"servers"`
	Security    yaml.Node `yaml:"security"`
}

type block struct {
	Name    string   `yaml:"name"`
	Service string   `yaml:"service"`
	Source  string   `yaml:"source"`
	Version string   `yaml:"version"`
	OpenAPI []string `yaml:"openapi"`
	Errors  string   `yaml:"errors"`
}

type prefixRegistry struct {
	Prefixes map[string]prefixOwner `yaml:"prefixes"`
}

type prefixOwner struct {
	Owner       string `yaml:"owner"`
	Team        string `yaml:"team"`
	Description string `yaml:"description"`
}

var (
	semverPattern    = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)
	blockNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

func (b block) tag() string {
	return "v" + b.Version
}

func decodeStrict(raw []byte, source string, into any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	return nil
}

func loadManifest(path string) (manifest, error) {
	var m manifest
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err := decodeStrict(raw, path, &m); err != nil {
		return m, err
	}
	var problems []string
	if m.Product.Title == "" || !semverPattern.MatchString(m.Product.Version) {
		problems = append(problems, "product needs a title and a SemVer version")
	}
	names := map[string]bool{}
	for _, b := range m.Blocks {
		switch {
		case !blockNamePattern.MatchString(b.Name):
			problems = append(problems, fmt.Sprintf("block %q: name must be lower case", b.Name))
		case names[b.Name]:
			problems = append(problems, fmt.Sprintf("block %s: listed twice", b.Name))
		case b.Service == "" || b.Source == "":
			problems = append(problems, fmt.Sprintf("block %s: service and source are required", b.Name))
		case !semverPattern.MatchString(b.Version):
			problems = append(problems, fmt.Sprintf("block %s: version %q is not SemVer X.Y.Z", b.Name, b.Version))
		case len(b.OpenAPI) == 0 && b.Errors == "":
			problems = append(problems, fmt.Sprintf("block %s: needs openapi specs, an errors catalog or both", b.Name))
		}
		names[b.Name] = true
	}
	if len(problems) > 0 {
		return m, fmt.Errorf("%s:\n  %s", path, strings.Join(problems, "\n  "))
	}
	return m, nil
}

func loadPrefixes(path string) (prefixRegistry, error) {
	var r prefixRegistry
	raw, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := decodeStrict(raw, path, &r); err != nil {
		return r, err
	}
	if len(r.Prefixes) == 0 {
		return r, fmt.Errorf("%s: no prefixes registered", path)
	}
	return r, nil
}

type sourceReader struct {
	root   string
	strict bool
	refs   map[string]string
}

func newSourceReader(root string, strict bool) *sourceReader {
	return &sourceReader{root: root, strict: strict, refs: map[string]string{}}
}

func (r *sourceReader) resolveRef(b block) (string, error) {
	if ref, ok := r.refs[b.Name]; ok {
		return ref, nil
	}
	dir := filepath.Join(r.root, b.Source)
	if _, err := os.Stat(dir); err != nil {
		return "", fmt.Errorf("block %s: source %s not found under %s", b.Name, b.Source, r.root)
	}
	ref := ""
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/tags/"+b.tag()+"^{commit}").Output()
	switch {
	case err == nil:
		ref = strings.TrimSpace(string(out))
	case r.strict:
		return "", fmt.Errorf("block %s: release tag %s not found in %s", b.Name, b.tag(), b.Source)
	default:
		slog.Warn("release tag not found, reading the working tree", "block", b.Name, "tag", b.tag(), "source", b.Source)
	}
	r.refs[b.Name] = ref
	return ref, nil
}

func (r *sourceReader) readFile(b block, path string) ([]byte, error) {
	ref, err := r.resolveRef(b)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(r.root, b.Source)
	if ref == "" {
		return os.ReadFile(filepath.Join(dir, path))
	}
	prefix, err := exec.Command("git", "-C", dir, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, fmt.Errorf("block %s: %w", b.Name, err)
	}
	var stderr bytes.Buffer
	show := exec.Command("git", "-C", dir, "show", ref+":"+strings.TrimSpace(string(prefix))+filepath.ToSlash(path))
	show.Stderr = &stderr
	raw, err := show.Output()
	if err != nil {
		return nil, fmt.Errorf("block %s: %s not found at %s: %s", b.Name, path, b.tag(), strings.TrimSpace(stderr.String()))
	}
	return raw, nil
}

func bumpVersion(path, blockName, version string) error {
	version = strings.TrimPrefix(version, "v")
	if blockName == "" || !semverPattern.MatchString(version) {
		return errors.New("usage: apidocs bump -block <block> -version X.Y.Z")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	blocks := lookup(doc.Content[0], "blocks")
	if blocks == nil {
		return fmt.Errorf("%s: no blocks", path)
	}
	for _, item := range blocks.Content {
		name := lookup(item, "name")
		if name == nil || name.Value != blockName {
			continue
		}
		current := lookup(item, "version")
		if current == nil || current.Kind != yaml.ScalarNode {
			return fmt.Errorf("%s: block %s has no version", path, blockName)
		}
		if current.Value == version {
			return fmt.Errorf("%s: block %s is already at %s", path, blockName, version)
		}
		updated, err := replaceScalar(raw, current, version)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if _, err := decodeManifestBytes(updated, path); err != nil {
			return err
		}
		slog.Info("manifest bumped", "block", blockName, "from", current.Value, "to", version)
		return os.WriteFile(path, updated, 0o644)
	}
	return fmt.Errorf("%s: block %s not found", path, blockName)
}

func decodeManifestBytes(raw []byte, source string) (manifest, error) {
	var m manifest
	return m, decodeStrict(raw, source, &m)
}

func replaceScalar(raw []byte, node *yaml.Node, value string) ([]byte, error) {
	line := 1
	start := -1
	for i := range raw {
		if line == node.Line {
			start = i + node.Column - 1
			break
		}
		if raw[i] == '\n' {
			line++
		}
	}
	width := len(node.Value)
	if node.Style == yaml.DoubleQuotedStyle || node.Style == yaml.SingleQuotedStyle {
		width += 2
		value = string(raw[start]) + value + string(raw[start])
	}
	if start < 0 || start+width > len(raw) {
		return nil, errors.New("could not locate the version in the file")
	}
	return append(append(append([]byte(nil), raw[:start]...), value...), raw[start+width:]...), nil
}
