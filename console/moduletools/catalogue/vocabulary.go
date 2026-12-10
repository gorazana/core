package catalogue

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/text/unicode/norm"
)

type vocabularyRule struct {
	name     string
	words    map[string][]string
	industry bool
}

// vocabularyPolicy holds the reviewed exceptions from vocabulary-policy.json,
// embedded so the policy travels with the Core module: a generated
// application's inventory has no Core checkout to read it from, and Core's own
// checks compile the same file, so there is one source of truth.
//
//go:embed vocabulary-policy.json
var vocabularyPolicy []byte

// vocabularyPolicyPath names the embedded policy in diagnostics.
const vocabularyPolicyPath = "github.com/gorazana/core/console/moduletools/catalogue/vocabulary-policy.json"

type vocabularyException struct {
	Module   string `json:"module"`
	Language string `json:"language"`
	Key      string `json:"key"`
	Rule     string `json:"rule"`
	SHA256   string `json:"sha256"`
	Reason   string `json:"reason"`
}

// CheckVocabulary is a bounded, reviewable lexical check, not a claim of
// complete semantic neutrality. It reads string values only. Configured labels
// stay private: diagnostics name a rule and message key, never the input value.
// Exact reviewed exceptions are bound to the source message hash, so edits
// cannot silently inherit an old interpretation.
func CheckVocabulary(root string, entries []InventoryEntry) ([]Diagnostic, []string) {
	entries, links := currentSourceEntries(root, entries)
	diagnostics, coverage := checkVocabulary(root, entries, true)
	diagnostics = append(diagnostics, links...)
	sortDiagnostics(diagnostics)
	return diagnostics, coverage
}

// checkVocabulary with deployment=false uses only the literal source label
// defaults, ignoring .env and the process environment, so a repository test
// depends on source alone. The artisan check passes true: a deployer's
// configured labels are what it reviews.
func checkVocabulary(root string, entries []InventoryEntry, deployment bool) ([]Diagnostic, []string) {
	diagnostics := []Diagnostic{}
	rules := []vocabularyRule{
		{name: "developer.tenant", words: map[string][]string{"en": {"tenant", "tenants"}, "fr": {"tenant", "tenants", "locataire", "locataires"}}},
		{name: "industry.school", industry: true, words: map[string][]string{"en": {"school", "schools"}, "fr": {"école", "écoles"}}},
		{name: "industry.student", industry: true, words: map[string][]string{"en": {"student", "students"}, "fr": {"élève", "élèves", "étudiant", "étudiants", "étudiante", "étudiantes"}}},
		{name: "industry.guest", industry: true, words: map[string][]string{"en": {"guest", "guests"}, "fr": {"invité", "invités", "invitée", "invitées"}}},
		{name: "industry.patient", industry: true, words: map[string][]string{"en": {"patient", "patients"}, "fr": {"patient", "patients", "patiente", "patientes"}}},
	}
	defaults, defaultDiagnostics := sourceProductDefaults(root)
	diagnostics = append(diagnostics, defaultDiagnostics...)
	environment := map[string]string{}
	if deployment {
		var environmentDiagnostics []Diagnostic
		environment, environmentDiagnostics = readSourceEnvironment(root)
		diagnostics = append(diagnostics, environmentDiagnostics...)
	}
	for _, label := range []struct{ name, input string }{{"productName", "APP_NAME"}, {"tenantLabel", "APP_TENANT_LABEL"}, {"tenantLabelPlural", "APP_TENANT_LABEL_PLURAL"}} {
		words := []string{}
		for _, value := range []string{defaults[label.input], environment[label.input]} {
			if value = normalizeVocabulary(value); value != "" && !slices.Contains(words, value) {
				words = append(words, value)
			}
		}
		rules = append(rules, vocabularyRule{name: label.name, words: map[string][]string{"en": words, "fr": words}})
	}
	exceptions, err := readVocabularyExceptions(vocabularyPolicy, rules)
	if err != nil {
		diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary.policy", Path: vocabularyPolicyPath, Message: err.Error()})
		exceptions = nil // Invalid policy cannot authorize an exception.
	}
	owners := append([]InventoryEntry{}, entries...)
	if _, err := readInventoryFile(root, "core/resources/lang/en.json"); !errors.Is(err, fs.ErrNotExist) {
		owners = append(owners, InventoryEntry{Key: "core", Path: "core"})
	} else if _, err := readInventoryFile(root, "core/resources/lang/fr.json"); !errors.Is(err, fs.ErrNotExist) {
		owners = append(owners, InventoryEntry{Key: "core", Path: "core"})
	}
	accepted, inspected := 0, 0
	articlesInspected := 0
	for _, owner := range owners {
		if owner.Key != "core" && owner.Manifest == nil {
			continue
		}
		articles, articleDiagnostics := helpArticleFiles(root, owner)
		diagnostics = append(diagnostics, articleDiagnostics...)
		for _, language := range []string{"en", "fr"} {
			file := path.Join(owner.Path, "resources/lang", language+".json")
			values, err := readSourceCatalogue(root, owner, path.Join("resources/lang", language+".json"))
			if err != nil {
				diagnostics = append(diagnostics, inventoryIODiagnostic(root, "vocabulary.catalogue", owner.Key, file, err))
				values = map[string]string{}
			}
			inspected += len(values)
			// Each source text keeps its raw value (bound by exception hashes),
			// the text matched against the rules, and the file it came from.
			type source struct{ raw, text, file, label string }
			sources := map[string]source{}
			for key, value := range values {
				sources[key] = source{raw: value, text: value, file: file, label: "message " + key}
			}
			// Help article Markdown is shown to people as written: it has no
			// label interpolation, so it must use everyday wording itself.
			for _, article := range articles[language] {
				raw, err := owner.readFile(root, strings.TrimPrefix(article.file, owner.Path+"/"))
				if err != nil {
					diagnostics = append(diagnostics, inventoryIODiagnostic(root, "vocabulary.help_article", owner.Key, article.file, err))
					continue
				}
				articlesInspected++
				key := "help_article:" + article.name
				if previous, repeated := sources[key]; repeated {
					diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary.help_article", Module: owner.Key, Path: article.file, Message: "help article " + article.name + " repeats " + previous.file + "; article names must be unique per owner"})
					continue
				}
				sources[key] = source{raw: string(raw), text: helpArticleProse(string(raw)), file: article.file, label: "help article " + article.name}
			}
			validExceptions := map[string]bool{}
			for _, exception := range exceptions {
				if exception.Module != owner.Key || exception.Language != language {
					continue
				}
				value, present := sources[exception.Key]
				if !present || exception.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(value.raw))) {
					target, label := file, "message "+exception.Key
					if present {
						target, label = value.file, value.label
					} else if name, article := strings.CutPrefix(exception.Key, "help_article:"); article {
						target, label = path.Join(owner.Path, "providers/help_articles", name, language+".md"), "help article "+name
					}
					diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary.exception_stale", Module: owner.Key, Path: target, Message: "reviewed exception no longer matches " + label + " for rule " + exception.Rule})
					continue
				}
				validExceptions[exception.Key+"\x00"+exception.Rule] = true
			}
			usedExceptions := map[string]bool{}
			for key, value := range sources {
				text := normalizeVocabulary(sourcePlaceholder.ReplaceAllString(value.text, " "))
				for _, rule := range rules {
					if rule.industry && owner.Key != "core" {
						continue
					}
					matched := slices.ContainsFunc(rule.words[language], func(word string) bool { return containsVocabularyWord(text, normalizeVocabulary(word)) })
					if !matched {
						continue
					}
					exceptionKey := key + "\x00" + rule.name
					if validExceptions[exceptionKey] {
						accepted++
						usedExceptions[exceptionKey] = true
						continue
					}
					diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary." + rule.name, Module: owner.Key, Path: value.file, Message: value.label + " matches " + rule.name + "; use a configured label or review the distinct domain meaning"})
				}
			}
			for key := range validExceptions {
				message, rule, _ := strings.Cut(key, "\x00")
				if labelRule(rule) {
					// A product's own label decides whether a reviewed exception
					// for the configured name matches; a product whose label
					// differs (starter:init, module:add) does not need it.
					continue
				}
				if !usedExceptions[key] {
					value := sources[message]
					diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary.exception_unused", Module: owner.Key, Path: value.file, Message: "reviewed exception is not needed for " + value.label + " and rule " + rule})
				}
			}
		}
	}
	coverage := []string{
		fmt.Sprintf("Vocabulary checked %d English/French catalogue values and %d help article files; %d exact source-hash-bound exceptions applied.", inspected, articlesInspected, accepted),
		"Vocabulary inputs: literal source defaults plus supplied APP_NAME, APP_TENANT_LABEL and APP_TENANT_LABEL_PLURAL inputs; values are not printed. Database settings and custom translation overrides are not inspected.",
		"Lexical coverage: configured labels and developer tenant/locataire words in every owner's catalogue values and help article prose; the explicit school/student/guest/patient examples with listed English/French forms in Core's own text only. Identifiers, placeholders, link targets, URLs and Markdown code are excluded; other languages, direct component literals and semantic neutrality still require review.",
	}
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics), coverage
}

type helpArticleFile struct{ name, file string }

// helpArticleFiles lists <dir>/help_articles/<article>/<language>.md under an
// owner, the layout every provider embeds. Symbolic links are not followed.
func helpArticleFiles(root string, owner InventoryEntry) (map[string][]helpArticleFile, []Diagnostic) {
	files, diagnostics := map[string][]helpArticleFile{}, []Diagnostic{}
	base := owner.sourceDirectory(root)
	err := filepath.WalkDir(base, func(file string, item fs.DirEntry, walkErr error) error {
		name, _ := filepath.Rel(base, file)
		relative := path.Join(owner.Path, filepath.ToSlash(name))
		if walkErr != nil {
			diagnostics = append(diagnostics, inventoryIODiagnostic(root, "vocabulary.help_article", owner.Key, relative, walkErr))
			return nil
		}
		if item.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if item.IsDir() {
			if file != base && (strings.HasPrefix(item.Name(), ".") || item.Name() == "node_modules" || item.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		article := path.Dir(relative)
		language := strings.TrimSuffix(item.Name(), ".md")
		if path.Base(path.Dir(article)) != "help_articles" || (item.Name() != "en.md" && item.Name() != "fr.md") {
			return nil
		}
		files[language] = append(files[language], helpArticleFile{name: path.Base(article), file: relative})
		return nil
	})
	if err != nil {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "vocabulary.help_article", owner.Key, owner.Path, err))
	}
	return files, diagnostics
}

var (
	markdownFence      = regexp.MustCompile("(?ms)^[ \t]*(```|~~~).*?^[ \t]*(```|~~~)[ \t]*$")
	markdownInlineCode = regexp.MustCompile("`[^`\n]*`")
	markdownLinkTarget = regexp.MustCompile(`\]\([^)\s]*(\s+"[^"]*")?\)`)
	markdownAutolink   = regexp.MustCompile(`<[a-zA-Z][a-zA-Z0-9+.-]*:[^>\s]*>|https?://[^\s)>\]]+`)
)

// helpArticleProse keeps the words a reader sees: link text stays, while link
// targets, URLs, inline code and fenced code (technical identifiers) go.
func helpArticleProse(markdown string) string {
	markdown = markdownFence.ReplaceAllString(markdown, " ")
	markdown = markdownInlineCode.ReplaceAllString(markdown, " ")
	markdown = markdownLinkTarget.ReplaceAllString(markdown, "] ")
	return markdownAutolink.ReplaceAllString(markdown, " ")
}

func normalizeVocabulary(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(value)), " "))
}

func containsVocabularyWord(value, word string) bool {
	if word == "" {
		return false
	}
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' }
	for offset := 0; offset <= len(value)-len(word); {
		index := strings.Index(value[offset:], word)
		if index < 0 {
			return false
		}
		start, end := offset+index, offset+index+len(word)
		before, after := false, false
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(value[:start])
			before = isWord(r)
		}
		if end < len(value) {
			r, _ := utf8.DecodeRuneInString(value[end:])
			after = isWord(r)
		}
		if !before && !after {
			return true
		}
		_, size := utf8.DecodeRuneInString(value[start:])
		offset = start + size
	}
	return false
}

func sourceProductDefaults(root string) (map[string]string, []Diagnostic) {
	values, diagnostics := map[string]string{}, []Diagnostic{}
	file := "config/app.go"
	raw, err := readInventoryFile(root, file)
	if err != nil {
		return values, []Diagnostic{inventoryIODiagnostic(root, "vocabulary.defaults", "", file, err)}
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, raw, 0)
	if err != nil {
		return values, []Diagnostic{{Code: "vocabulary.defaults", Path: file, Message: "source configuration could not be parsed; label defaults were not inferred"}}
	}
	wanted := map[string]bool{"APP_NAME": true, "APP_TENANT_LABEL": true, "APP_TENANT_LABEL_PLURAL": true}
	counts := map[string]int{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Env" {
			return true
		}
		input, ok := call.Args[0].(*ast.BasicLit)
		if !ok || input.Kind != token.STRING {
			return true
		}
		name, err := strconv.Unquote(input.Value)
		if err != nil || !wanted[name] {
			return true
		}
		counts[name]++
		literal, ok := call.Args[1].(*ast.BasicLit)
		if ok && literal.Kind == token.STRING {
			if value, err := strconv.Unquote(literal.Value); err == nil {
				values[name] = value
			}
		}
		return true
	})
	for name := range wanted {
		if _, present := values[name]; !present || counts[name] != 1 {
			delete(values, name)
			diagnostics = append(diagnostics, Diagnostic{Code: "vocabulary.defaults", Path: file, Message: "expected one literal source default for " + name + "; computed defaults require explicit review"})
		}
	}
	return values, diagnostics
}

func readVocabularyExceptions(raw []byte, rules []vocabularyRule) ([]vocabularyException, error) {
	type policy struct {
		Schema     int                   `json:"schema"`
		Exceptions []vocabularyException `json:"exceptions"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := validateJSONValue(decoder, reflect.TypeFor[policy](), "vocabularyPolicy", false); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("vocabulary policy must contain one JSON document")
	}
	var data policy
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Schema != 1 {
		return nil, fmt.Errorf("vocabulary policy schema must be 1")
	}
	seen := map[string]bool{}
	for _, exception := range data.Exceptions {
		if exception.Module != "core" {
			if err := manifest.CheckKey(exception.Module); err != nil {
				return nil, fmt.Errorf("vocabulary exception owner: %w", err)
			}
		}
		if exception.Language != "en" && exception.Language != "fr" {
			return nil, fmt.Errorf("vocabulary exceptions require an explicit en/fr language")
		}
		if !slices.ContainsFunc(rules, func(rule vocabularyRule) bool { return rule.name == exception.Rule }) {
			return nil, fmt.Errorf("unknown vocabulary exception rule %q", exception.Rule)
		}
		if len(exception.SHA256) != 64 || strings.Trim(exception.SHA256, "0123456789abcdef") != "" {
			return nil, fmt.Errorf("vocabulary exception must bind a lowercase SHA-256 source-message digest")
		}
		key := strings.Join([]string{exception.Module, exception.Language, exception.Key, exception.Rule}, "\x00")
		if seen[key] {
			return nil, fmt.Errorf("vocabulary policy repeats an exact message/rule exception")
		}
		seen[key] = true
	}
	return data.Exceptions, nil
}

// labelRule reports the rules built from configurable labels (the product
// name and the everyday name for an organisation).
func labelRule(name string) bool {
	return name == "productName" || name == "tenantLabel" || name == "tenantLabelPlural"
}
