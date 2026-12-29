package renderer

import (
	"fmt"
	"html"
	"log"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/dmatryx/go-test-summary/internal/checks"
	"github.com/dmatryx/go-test-summary/internal/results"
)

const (
	// GitHub rejects a step summary larger than 1 MiB
	maxSummaryBytes = 1024 * 1024
	// Limit for each block of output once the summary has to be trimmed
	trimmedOutputBytes = 10 * 1024
)

// detail is how much of the results to include, reduced until the summary fits
type detail int

const (
	fullDetail    detail = iota // everything
	failureDetail               // output for failed packages only, shortened
	countsOnly                  // the package table
)

type Renderer struct {
	TestResults          results.TestingResults
	HideUntestedPackages bool
	Checks               []checks.Result
}

func (t *Renderer) testIcon(icon string) string {
	if icon == "pass" {
		return "🟢"
	} else if icon == "fail" {
		return "🔴"
	} else if icon == "skip" {
		return "🟡"
	} else if icon == "test" {
		return "🔬"
	} else if icon == "output" {
		return "🖨"
	} else if icon == "results" {
		return "📝"
	} else if icon == "package" {
		return "📦"
	} else if icon == "duration" {
		return "⏳"
	} else {
		return ""
	}
}

// codeBlock fences text with more backticks than it contains, so that output cannot end the block early
func codeBlock(text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return "\n\n" + fence + "\n" + text + fence + "\n\n"
}

// tail keeps the end of text, which is where failures are reported
func tail(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return "[trimmed]\n" + strings.ToValidUTF8(text[len(text)-limit:], "")
}

func failed(result results.PackageResult) bool {
	return result.PackageEvent.Action == "fail"
}

func packageOutput(result results.PackageResult) (string, int) {
	var output strings.Builder
	lines := 0
	for _, event := range slices.Concat(result.PackageLevelEvents, result.Events) {
		if len(event.Output) > 0 {
			output.WriteString(event.Output)
			lines++
		}
	}
	return output.String(), lines
}

func (t *Renderer) getTestList(tests results.TestDetails) string {
	list := "<details><summary>" + t.testIcon("test") + " Tests</summary><ul>"
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		testResult := tests[name]
		if len(testResult.Subtests) == 0 {
			// If there are no subtests, show this as a bullet point
			list += "<li>" + t.testIcon(testResult.TestStatusResult) + "<code>" + html.EscapeString(name) + "</code></li>"
			continue
		}
		// If there are subtests, show this as a collapseable summary section
		list += fmt.Sprintf("<li><details><summary>%s<code>%s</code> <small>(%d subtests)</small></summary><ul>", t.testIcon(testResult.TestStatusResult), html.EscapeString(name), len(testResult.Subtests))
		for _, key := range slices.Sorted(maps.Keys(testResult.Subtests)) {
			list += "<li>" + t.testIcon(testResult.Subtests[key].TestStatusResult) + "<code>" + html.EscapeString(key) + "</code></li>"
		}
		list += "</ul></details></li>"
	}
	return list + "</ul></details>"
}

func (t *Renderer) getOutputSection(result results.PackageResult, level detail) string {
	if level == countsOnly || (level == failureDetail && !failed(result)) {
		return ""
	}
	output, lines := packageOutput(result)
	if level == failureDetail {
		output = tail(output, trimmedOutputBytes)
	}
	if lines > 1 {
		return "<details><summary>" + t.testIcon("output") + " Output</summary>" + codeBlock(output) + "</details>"
	}
	return codeBlock(output)
}

func (t *Renderer) getPackageDetails(level detail) string {
	var tableBody strings.Builder
	tableBody.WriteString("<tr>" +
		"<th>" + t.testIcon("package") + " Package</th>" +
		"<th>" + t.testIcon("pass") + " Pass</th>" +
		"<th>" + t.testIcon("fail") + " Fail</th>" +
		"<th>" + t.testIcon("skip") + " Skip</th>" +
		"<th>" + t.testIcon("duration") + " Dur</th>" +
		"</tr>")
	packageResults := slices.SortedFunc(slices.Values(t.TestResults.PackageResults), func(a, b results.PackageResult) int {
		return strings.Compare(a.PackageEvent.Package, b.PackageEvent.Package)
	})
	for _, result := range packageResults {
		// A failed package is always shown: one which does not build has no tests
		if !result.HasTests() && !failed(result) && t.HideUntestedPackages {
			continue
		}
		icon := result.PackageEvent.Action
		if !result.HasTests() && !failed(result) {
			icon = "skip"
		}
		fmt.Fprintf(&tableBody,
			"<tr><td>%s<br><sub><i>%s</i></sub></td><td>%d</td><td>%d</td><td>%d</td><td>%.1fms</td></tr>",
			t.testIcon(icon)+" <code>"+html.EscapeString(result.PackageEvent.Package)+"</code>",
			result.Coverage,
			result.TestStatusResults["pass"],
			result.TestStatusResults["fail"],
			result.TestStatusResults["skip"],
			result.PackageEvent.Elapsed*1000)
		details := t.getOutputSection(result, level)
		if result.HasTests() && level != countsOnly {
			details = t.getTestList(result.Tests) + details
		}
		if details != "" {
			tableBody.WriteString("<tr><td colspan=\"5\">" + details + "</td></tr>")
		}
	}
	return "<table>" + tableBody.String() + "</table>\n"
}

func (t *Renderer) getChecks(level detail) string {
	if len(t.Checks) == 0 {
		return ""
	}
	table := "<table><tr><th>Check</th><th>Path</th><th>Result</th></tr>"
	failures := ""
	for _, check := range t.Checks {
		icon := t.testIcon("pass")
		if !check.Passed {
			icon = t.testIcon("fail")
			if level != countsOnly {
				output := check.Output
				if level == failureDetail {
					output = tail(output, trimmedOutputBytes)
				}
				failures += "<details><summary>" + html.EscapeString(check.Name+" ("+check.Directory+")") + "</summary>" + codeBlock(output) + "</details>\n"
			}
		}
		table += "<tr><td>" + check.Name + "</td><td><code>" + html.EscapeString(check.Directory) + "</code></td><td>" + icon + "</td></tr>"
	}
	return table + "</table>\n\n" + failures + "\n"
}

func (t *Renderer) getSummaryText() string {
	total := 0
	statusTotals := make(map[string]int)
	for _, result := range t.TestResults.PackageResults {
		for statusType, i2 := range result.TestStatusResults {
			total += i2
			statusTotals[statusType] += i2
		}
	}
	summaryText := fmt.Sprintf("%d test", total)
	if total != 1 {
		summaryText += "s"
	}
	if total != 0 {
		summaryText += fmt.Sprintf(" (%d pass, %d fail, %d skip)", statusTotals["pass"], statusTotals["fail"], statusTotals["skip"])
	}
	if t.HideUntestedPackages {
		skippedQuantity := 0
		for _, result := range t.TestResults.PackageResults {
			if !result.HasTests() && !failed(result) {
				skippedQuantity += 1
			}
		}
		if skippedQuantity == 1 {
			summaryText += " -- 1 package with no tests."
		} else if skippedQuantity > 1 {
			summaryText += fmt.Sprintf(" -- %d packages with no tests.", skippedQuantity)
		}
	}
	failedChecks := 0
	for _, check := range t.Checks {
		if !check.Passed {
			failedChecks++
		}
	}
	if failedChecks > 0 {
		summaryText += fmt.Sprintf(" -- %d failed check(s).", failedChecks)
	}
	summaryText += "\n\n"
	return summaryText
}

func (t *Renderer) getPreAndPostOutputText(level detail) string {
	text := t.TestResults.NonTestOutput
	if text == "" {
		return ""
	}
	if level != fullDetail {
		text = tail(text, trimmedOutputBytes)
	}
	return "<small><details><summary><code>Non Test Output</code></summary>" + codeBlock(text) + "</details></small>"
}

func (t *Renderer) Header(headerLevel int, headerText string) string {
	output := " " + headerText + "\n\n"
	for i := 0; i < headerLevel; i++ {
		output = "#" + output
	}
	return output
}

func (t *Renderer) build(level detail) string {
	output := t.Header(2, t.testIcon("results")+" Test summary")
	if t.TestResults.ModuleName != "" {
		output += t.Header(3, "`"+t.TestResults.ModuleName+"`")
	}
	if level != fullDetail {
		output += "_Trimmed to fit GitHub's summary size limit. Full output is in the job log._\n\n"
	}
	output += t.getPreAndPostOutputText(level)
	output += t.getSummaryText()
	if level <= countsOnly {
		output += t.getChecks(level)
		output += t.getPackageDetails(level)
	}
	return output
}

// markdown returns the most detailed summary which fits within GitHub's limit
func (t *Renderer) markdown() (string, detail) {
	level := fullDetail
	output := t.build(level)
	// The level after countsOnly drops the table, leaving the totals
	for len(output) > maxSummaryBytes && level <= countsOnly {
		level++
		output = t.build(level)
	}
	return output, level
}

func (t *Renderer) Render() {
	output, _ := t.markdown()
	// Output a table of the package results
	outputFile := os.Getenv("GITHUB_STEP_SUMMARY")

	// If the file doesn't exist, create it, or append to the file
	f, err := os.OpenFile(outputFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := f.Write([]byte(output)); err != nil {
		f.Close() // ignore error; Write error takes precedence
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
