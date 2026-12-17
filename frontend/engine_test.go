package frontend

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	textRegex        = regexp.MustCompile(`(?m)^    (\w+): (.+),$`)
	placeholderRegex = regexp.MustCompile(`\{\w+}`)
)

// TestLanguages checks that every language has all texts of the slides, with the same placeholders.
func TestLanguages(t *testing.T) {
	const dir = "app/engine/"
	read := func(name string) map[string][]string {
		content, err := os.ReadFile(dir + "lang/" + name)
		if err != nil {
			t.Fatal(err)
		}
		texts := make(map[string][]string)
		for _, match := range textRegex.FindAllStringSubmatch(string(content), -1) {
			placeholders := placeholderRegex.FindAllString(match[2], -1)
			slices.Sort(placeholders)
			texts[match[1]] = slices.Compact(placeholders)
		}
		return texts
	}

	languages, err := os.ReadFile(dir + "i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(dir + "lang/*.js")
	if err != nil || len(files) < 2 {
		t.Fatalf("no languages found: %v", err)
	}
	english := read("en.js")
	for _, file := range files {
		name := filepath.Base(file)
		if code := strings.TrimSuffix(name, ".js"); !strings.Contains(string(languages), `"`+code+`": {label`) {
			t.Errorf("%s is not in LANGUAGES", name)
		}
		texts := read(name)
		for key, placeholders := range english {
			got, ok := texts[key]
			if !ok {
				t.Errorf("%s: %s is missing", name, key)
			} else if !slices.Equal(got, placeholders) {
				t.Errorf("%s: %s has placeholders %v, want %v", name, key, got, placeholders)
			}
		}
		if len(texts) != len(english) {
			t.Errorf("%s has %d texts, want %d", name, len(texts), len(english))
		}
	}
}

// TestThemeFiles checks that the fonts, tracks and drawings the website offers are there.
func TestThemeFiles(t *testing.T) {
	files := regexp.MustCompile(`"/((?:fonts|music)/[^"]+)"`)
	for _, name := range []string{"themes.js", "tracks.js", "randomize.js"} {
		content, err := os.ReadFile("app/engine/" + name)
		if err != nil {
			t.Fatal(err)
		}
		found := files.FindAllStringSubmatch(string(content), -1)
		if len(found) == 0 {
			t.Errorf("%s mentions no files", name)
		}
		for _, match := range found {
			if _, err = os.Stat("public/" + match[1]); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}

	// The creatures are named by their element.
	content, err := os.ReadFile("app/engine/designs/creatures.js")
	if err != nil {
		t.Fatal(err)
	}
	looks := regexp.MustCompile(`LOOKS = \{(.+)}`).FindStringSubmatch(string(content))
	if looks == nil {
		t.Fatal("creatures.js has no LOOKS")
	}
	creatures := []string{"bug-hexe"}
	for _, match := range regexp.MustCompile(`(\w+):`).FindAllStringSubmatch(looks[1], -1) {
		creatures = append(creatures, match[1])
	}
	for _, name := range creatures {
		if _, err = os.Stat("public/creatures/" + name + ".webp"); err != nil {
			t.Error(err)
		}
	}
}
