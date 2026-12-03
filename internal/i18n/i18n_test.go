package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// messages parses every locale file into code -> message ID -> message.
func messages(t *testing.T) map[string]map[string]*goi18n.Message {
	t.Helper()
	b := goi18n.NewBundle(language.English)
	b.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
	out := map[string]map[string]*goi18n.Message{}
	ents, err := files.ReadDir("locales")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		data, _ := files.ReadFile("locales/" + e.Name())
		mf, err := b.ParseMessageFileBytes(data, e.Name())
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		m := map[string]*goi18n.Message{}
		for _, msg := range mf.Messages {
			m[msg.ID] = msg
		}
		out[mf.Tag.String()] = m
	}
	if len(out) < 4 {
		t.Fatalf("expected at least 4 languages, got %d", len(out))
	}
	return out
}

var fieldRe = regexp.MustCompile(`{{-?\s*\.(\w+)`)

// fields lists the {{.Name}} fields used by any form of m, sorted.
func fields(m *goi18n.Message) []string {
	var out []string
	for _, s := range forms(m) {
		for _, f := range fieldRe.FindAllStringSubmatch(s, -1) {
			if !slices.Contains(out, f[1]) {
				out = append(out, f[1])
			}
		}
	}
	slices.Sort(out)
	return out
}

func forms(m *goi18n.Message) []string {
	var out []string
	for _, s := range []string{m.Zero, m.One, m.Two, m.Few, m.Many, m.Other} {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func plural(m *goi18n.Message) bool { return m.One != "" || m.Few != "" || m.Many != "" }

func TestLocalesMatchEnglish(t *testing.T) {
	all := messages(t)
	en := all[Default]
	for code, msgs := range all {
		if msgs["language.name"] == nil {
			t.Errorf("%s: language.name missing", code)
		}
		for id, m := range en {
			tm := msgs[id]
			if tm == nil {
				t.Errorf("%s: missing %s", code, id)
				continue
			}
			if tm.Other == "" && m.Other != "" {
				t.Errorf("%s: %s is empty", code, id)
			}
			if a, b := strings.Join(fields(m), ","), strings.Join(fields(tm), ","); a != b {
				t.Errorf("%s: %s uses fields %q, English uses %q", code, id, b, a)
			}
			if plural(m) != plural(tm) {
				t.Errorf("%s: %s: plural forms in only one of English and this language", code, id)
			}
		}
		for id := range msgs {
			if en[id] == nil {
				t.Errorf("%s: %s is not in en.yaml", code, id)
			}
		}
	}
}

// Every plural form a language needs must be there: localize the counted
// messages with counts that hit each CLDR category.
func TestPluralForms(t *testing.T) {
	all := messages(t)
	load()
	for code := range all {
		loc := goi18n.NewLocalizer(bundle, code)
		for id, m := range all[Default] {
			if !plural(m) {
				continue
			}
			data := Args{}
			for _, f := range fields(m) {
				data[f] = "x"
			}
			for _, n := range []int{0, 1, 2, 3, 5, 11, 12, 21, 22, 25, 101, 1000000} {
				data["Count"] = n
				if _, err := loc.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data, PluralCount: n}); err != nil {
					t.Errorf("%s: %s with count %d: %v", code, id, n, err)
				}
			}
		}
	}
}

// Every T("key", Args{…}) in the code must name a message that exists in
// English and pass exactly the fields it uses.
func TestCodeCalls(t *testing.T) {
	en := messages(t)[Default]
	root := filepath.Join("..", "..")
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "third_party" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !isT(call.Fun) {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true // key built at run time
			}
			key, _ := strconv.Unquote(lit.Value)
			n++
			pos := fset.Position(call.Pos())
			m := en[key]
			if m == nil {
				t.Errorf("%s: message %q is not in en.yaml", pos, key)
				return true
			}
			var passed []string
			if len(call.Args) > 1 {
				cl, ok := call.Args[1].(*ast.CompositeLit)
				if !ok {
					return true // a map built elsewhere: can't check
				}
				for _, el := range cl.Elts {
					if kv, ok := el.(*ast.KeyValueExpr); ok {
						if k, ok := kv.Key.(*ast.BasicLit); ok {
							s, _ := strconv.Unquote(k.Value)
							passed = append(passed, s)
						}
					}
				}
			}
			slices.Sort(passed)
			if a, b := strings.Join(fields(m), ","), strings.Join(passed, ","); a != b {
				t.Errorf("%s: %s gets fields %q, its message uses %q", pos, key, b, a)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 200 {
		t.Fatalf("found only %d T() calls; is the check still right?", n)
	}
}

func isT(fn ast.Expr) bool {
	switch fn := fn.(type) {
	case *ast.Ident:
		return fn.Name == "T"
	case *ast.SelectorExpr:
		x, ok := fn.X.(*ast.Ident)
		return ok && x.Name == "i18n" && fn.Sel.Name == "T"
	}
	return false
}

func TestTranslate(t *testing.T) {
	defer Set(Default)
	if got := T("task.failed", Args{"Task": "Install", "Error": "boom"}); got != "Install failed: boom" {
		t.Errorf("format: %q", got)
	}
	if got := T("browse.count", Args{"Count": 1}); got != "1 modpack" {
		t.Errorf("en one: %q", got)
	}
	Set("uk")
	if Current() != "uk" {
		t.Fatalf("Current = %s", Current())
	}
	for n, want := range map[int]string{1: "1 модпак", 3: "3 модпаки", 5: "5 модпаків", 21: "21 модпак"} {
		if got := T("browse.count", Args{"Count": n}); got != want {
			t.Errorf("uk %d: %q, want %q", n, got, want)
		}
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key: %q", got)
	}
	if langs := Languages(); langs[0].Code != Default || len(langs) < 4 {
		t.Errorf("languages: %v", langs)
	}
	if Set("xx") == "xx" {
		t.Error("unknown language accepted")
	}
}
