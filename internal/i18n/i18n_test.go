package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// verbs lists the fmt verbs of s ("%s", "%[2]d", …), sorted, so a
// translation that reorders its arguments still matches.
var verbRe = regexp.MustCompile(`%(\[\d+\])?[-+# 0]*\d*(\.\d+)?[a-zA-Z%]`)

func verbs(s string) []string {
	var out []string
	pos := 0
	for _, m := range verbRe.FindAllStringSubmatch(s, -1) {
		v := m[0]
		if v == "%%" {
			continue
		}
		kind := v[len(v)-1:]
		if m[1] == "" {
			pos++
			out = append(out, strings.Repeat("·", pos)+kind)
		} else {
			n := strings.Trim(m[1], "[]")
			out = append(out, strings.Repeat("·", atoi(n))+kind)
		}
	}
	sort.Strings(out)
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestLocalesMatchEnglish(t *testing.T) {
	load()
	if len(tables) < 4 {
		t.Fatalf("expected at least 4 languages, got %d", len(tables))
	}
	en := tables[Default]
	for code, tab := range tables {
		if tab["language.name"] == "" {
			t.Errorf("%s: language.name missing", code)
		}
		for k, v := range en {
			tv, ok := tab[k]
			if !ok {
				t.Errorf("%s: missing %s", code, k)
				continue
			}
			if strings.TrimSpace(tv) == "" && strings.TrimSpace(v) != "" {
				t.Errorf("%s: %s is empty", code, k)
			}
			if a, b := strings.Join(verbs(v), ","), strings.Join(verbs(tv), ","); a != b {
				t.Errorf("%s: %s has format verbs %q, English has %q", code, k, b, a)
			}
		}
		for k := range tab {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: %s is not in en.yaml", code, k)
			}
		}
	}
}

// Every T("literal") / i18n.T("literal") in the code must exist in English.
func TestCodeKeysExist(t *testing.T) {
	re := regexp.MustCompile(`\bT\("([a-zA-Z0-9_.]+)"`)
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
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				if strings.HasSuffix(m[1], ".") { // prefix of a key built at run time
					continue
				}
				n++
				if !Has(m[1]) {
					t.Errorf("%s: key %q is not in en.yaml", p, m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 200 {
		t.Fatalf("found only %d T() calls; is the pattern still right?", n)
	}
}

func TestFallbackAndFormat(t *testing.T) {
	defer Set(Default)
	Set("uk")
	if Current() != "uk" {
		t.Fatalf("Current = %s", Current())
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key: %q", got)
	}
	if got := T("tab.settings"); got == "" || got == tables[Default]["tab.settings"] {
		t.Errorf("uk tab.settings = %q", got)
	}
	Set(Default)
	if got := T("task.failed", "Install", "boom"); got != "Install failed: boom" {
		t.Errorf("format: %q", got)
	}
	if langs := Languages(); langs[0].Code != Default {
		t.Errorf("English should come first: %v", langs)
	}
}

func TestVerbs(t *testing.T) {
	a := strings.Join(verbs("Update %s to %s (%d)"), ",")
	b := strings.Join(verbs("%[3]d: %[2]s ← %[1]s"), ",")
	if a != b {
		t.Errorf("%s != %s", a, b)
	}
}
