package renderer

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dmatryx/go-test-summary/internal/checks"
	"github.com/dmatryx/go-test-summary/internal/events"
	"github.com/dmatryx/go-test-summary/internal/results"
)

func pkg(name, action string, passes int, output ...string) results.PackageResult {
	result := results.PackageResult{
		PackageEvent:      events.TestEvent{Package: name, Action: action},
		TestStatusResults: map[string]int{"pass": passes},
		Tests:             results.TestDetails{},
	}
	for _, line := range output {
		result.Events = append(result.Events, events.TestEvent{Output: line})
	}
	return result
}

func render(hideUntested bool, packages ...results.PackageResult) string {
	r := Renderer{TestResults: results.TestingResults{PackageResults: packages}, HideUntestedPackages: hideUntested}
	output, _ := r.markdown()
	return output
}

func assertContains(t *testing.T, output string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%.2000s", want, output)
		}
	}
}

func TestFailedPackageWithoutTestsIsNotHidden(t *testing.T) {
	output := render(true, pkg("example.com/broken", "fail", 0), pkg("example.com/empty", "pass", 0))

	assertContains(t, output, "🔴 <code>example.com/broken</code>", "1 package with no tests")
	if strings.Contains(output, "example.com/empty") {
		t.Error("expected the untested package to be hidden")
	}
}

func TestUntestedPackageIsYellow(t *testing.T) {
	assertContains(t, render(false, pkg("example.com/empty", "pass", 0)), "🟡 <code>example.com/empty</code>")
}

func TestNamesAndOutputAreEscaped(t *testing.T) {
	result := pkg("example.com/p", "pass", 1, "```\n", "<b>\n")
	result.Tests["Test/<script>"] = results.TestResult{TestStatusResult: "pass"}

	assertContains(t, render(false, result), "<code>Test/&lt;script&gt;</code>", "````\n```\n<b>\n````")
}

func TestSummaryIsTrimmedToFit(t *testing.T) {
	line := strings.Repeat("x", 1000) + "\n"
	output := make([]string, 1500)
	for i := range output {
		output[i] = line
	}
	summary := render(false, pkg("example.com/big", "fail", 1, append(output, "the failure\n")...))

	if len(summary) > maxSummaryBytes {
		t.Errorf("summary is %d bytes", len(summary))
	}
	assertContains(t, summary, "Trimmed to fit", "the failure", "example.com/big")
}

func TestHugeTableStillFits(t *testing.T) {
	var packages []results.PackageResult
	for i := range 20000 {
		packages = append(packages, pkg(fmt.Sprintf("example.com/p%d", i), "pass", 1))
	}

	summary := render(false, packages...)

	if len(summary) > maxSummaryBytes {
		t.Errorf("summary is %d bytes", len(summary))
	}
	assertContains(t, summary, "20000 tests")
}

func TestFailedChecksShowTheirOutput(t *testing.T) {
	r := Renderer{Checks: []checks.Result{
		{Directory: "a", Name: "go vet", Passed: true, Output: "quiet"},
		{Directory: "b", Name: "gofmt", Output: "bad.go\n"},
	}}

	output, _ := r.markdown()

	assertContains(t, output, "1 failed check(s)", "<summary>gofmt (b)</summary>", "bad.go")
	if strings.Contains(output, "quiet") {
		t.Error("expected no output for a passing check")
	}
}
