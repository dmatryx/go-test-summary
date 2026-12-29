package checks

import (
	"os"
	"path/filepath"
	"testing"
)

func module(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example.com/c\n\ngo 1.23\n", "c.go": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func passed(results []Result) map[string]bool {
	outcome := map[string]bool{}
	for _, result := range results {
		outcome[result.Name] = result.Passed
	}
	return outcome
}

func TestStaticChecks(t *testing.T) {
	all := Options{Tidy: true, Format: true, Vet: true}
	tests := map[string]struct {
		source string
		want   map[string]bool
	}{
		"clean":       {"package c\n", map[string]bool{"go mod tidy": true, "gofmt": true, "go vet": true}},
		"unformatted": {"package c\nfunc  F() {}\n", map[string]bool{"go mod tidy": true, "gofmt": false, "go vet": true}},
		"vet failure": {"package c\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\", \"x\") }\n", map[string]bool{"go mod tidy": true, "gofmt": true, "go vet": false}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := passed(Static(module(t, test.source), all))
			for check, want := range test.want {
				if got[check] != want {
					t.Errorf("%s passed = %t, want %t", check, got[check], want)
				}
			}
		})
	}
}

func TestMissingDirectoryFailsEveryCheck(t *testing.T) {
	for name, ok := range passed(Static("nope", Options{Tidy: true, Format: true, Vet: true})) {
		if ok {
			t.Errorf("%s passed for a missing directory", name)
		}
	}
}

func TestNothingSelected(t *testing.T) {
	if got := append(Static(".", Options{}), Vulnerabilities(".", Options{})...); len(got) != 0 {
		t.Errorf("expected no checks, got %v", got)
	}
}
