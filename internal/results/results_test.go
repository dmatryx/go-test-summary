package results

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const passingTest = "package p\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n"

var gotestsum string

// TestMain builds the version of gotestsum which the action uses
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gotestsum")
	if err != nil {
		log.Fatal(err)
	}
	gotestsum = filepath.Join(dir, "gotestsum")
	build := exec.Command("go", "build", "-C", "../../tools", "-o", gotestsum, "gotest.tools/gotestsum")
	if output, err := build.CombinedOutput(); err != nil {
		log.Fatalf("building gotestsum: %v\n%s", err, output)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func getResults(t *testing.T, directories []string) (TestingResults, int) {
	t.Helper()
	return GetTestResults(directories, Options{Gotestsum: gotestsum, ResultsDirectory: t.TempDir()})
}

// writeModule creates a module with one passing test in dir
func writeModule(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"go.mod": "module " + name + "\n\ngo 1.21\n", "p_test.go": passingTest}
	for file, content := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMissingDirectoryFails(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, ".", "example.com/root")

	results, exitCode := getResults(t, []string{"nope"})

	if exitCode == 0 {
		t.Error("expected a non-zero exit code")
	}
	if !strings.Contains(results.NonTestOutput, "nope") {
		t.Errorf("expected the directory to be named in the output, got %q", results.NonTestOutput)
	}
}

func TestLaterSuccessKeepsFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, "ok", "example.com/ok")

	if _, exitCode := getResults(t, []string{"nope", "ok"}); exitCode == 0 {
		t.Error("expected a non-zero exit code")
	}
}

func TestModulesBelowWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, "a", "example.com/svc_a/v2")
	writeModule(t, "b", "example.com/svc-b")

	results, exitCode := getResults(t, []string{"a", "b"})

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d: %s", exitCode, results.NonTestOutput)
	}
	if want := "example.com/svc_a/v2, example.com/svc-b"; results.ModuleName != want {
		t.Errorf("module name = %q, want %q", results.ModuleName, want)
	}
}

func TestBlankDirectoriesAreSkipped(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, "a", "example.com/a")

	results, exitCode := getResults(t, []string{"a", ""})

	if exitCode != 0 || len(results.PackageResults) != 1 {
		t.Errorf("exit code = %d, packages = %d, want 0 and 1", exitCode, len(results.PackageResults))
	}
}

func TestOnlyBlankDirectoriesTestsWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, ".", "example.com/root")

	results, exitCode := getResults(t, []string{""})

	if exitCode != 0 || len(results.PackageResults) != 1 {
		t.Errorf("exit code = %d, packages = %d, want 0 and 1", exitCode, len(results.PackageResults))
	}
}

func TestBuildFailureIsReportedAgainstItsPackage(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, ".", "example.com/root")
	if err := os.WriteFile("broken.go", []byte("package p\n\nfunc F() { missing() }\n"), 0644); err != nil {
		t.Fatal(err)
	}

	results, exitCode := getResults(t, []string{"."})

	if exitCode == 0 || len(results.PackageResults) != 1 {
		t.Fatalf("exit code = %d, packages = %d, want non-zero and 1", exitCode, len(results.PackageResults))
	}
	result := results.PackageResults[0]
	var output string
	for _, event := range result.PackageLevelEvents {
		output += event.Output
	}
	if result.PackageEvent.Package != "example.com/root" || !strings.Contains(output, "undefined: missing") {
		t.Errorf("package %q has output %q", result.PackageEvent.Package, output)
	}
}

func TestResultFilesAreWrittenPerDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	writeModule(t, "a/b", "example.com/ab")
	resultsDirectory := t.TempDir()

	GetTestResults([]string{"a/b"}, Options{Gotestsum: gotestsum, Race: true, ResultsDirectory: resultsDirectory})

	for _, file := range []string{"junit.xml", "test.json", "coverage.out"} {
		if _, err := os.Stat(filepath.Join(resultsDirectory, "1-a-b", file)); err != nil {
			t.Error(err)
		}
	}
}
