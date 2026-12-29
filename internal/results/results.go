package results

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dmatryx/go-test-summary/internal/events"
)

type TestingResults struct {
	ModuleName     string
	PackageResults []PackageResult
	NonTestOutput  string
}

type PackageResult struct {
	PackageEvent       events.TestEvent
	PackageLevelEvents []events.TestEvent
	Events             []events.TestEvent
	Coverage           string
	Tests              TestDetails
	TestStatusResults  map[string]int
}

type TestDetails map[string]TestResult

type TestResult struct {
	TestStatusResult string
	Subtests         TestDetails
}

var moduleRegexp = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)

// readModuleName returns the module declared by the 'go.mod' file in directory, or "" if there isn't one
func readModuleName(directory string) string {
	file, err := os.ReadFile(filepath.Join(directory, "go.mod"))
	if err != nil {
		return ""
	}
	matches := moduleRegexp.FindStringSubmatch(string(file))
	if matches == nil {
		return ""
	}
	return matches[1]
}

// getModuleName establishes what is being tested: the module in the working directory, otherwise the modules in the
// test directories
func (t *TestingResults) getModuleName(testDirectories []string) {
	if t.ModuleName = readModuleName("."); t.ModuleName != "" {
		return
	}
	var names []string
	for _, directory := range testDirectories {
		if name := readModuleName(directory); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	t.ModuleName = strings.Join(names, ", ")
}

// cleanDirectories drops blank entries, such as the one left by a trailing newline in the action input
func cleanDirectories(directories []string) []string {
	var cleaned []string
	for _, directory := range directories {
		if directory = strings.TrimSpace(directory); directory != "" {
			cleaned = append(cleaned, directory)
		}
	}
	if len(cleaned) == 0 {
		return []string{"."}
	}
	return cleaned
}

// buildOutput returns the compiler output for a failed build
func buildOutput(allEvents []events.TestEvent, importPath string) []events.TestEvent {
	var output []events.TestEvent
	for _, event := range allEvents {
		if event.Action == "build-output" && event.ImportPath == importPath {
			output = append(output, event)
		}
	}
	return output
}

// HasTests will return a boolean reflecting whether the package has tests
func (t *PackageResult) HasTests() bool {
	return t.testCount() > 0
}

// testCount totalizes all test results across the entire package
func (t *PackageResult) testCount() int {
	var total int
	for _, result := range events.TestStatusResults {
		total += t.TestStatusResults[result]
	}
	return total
}

// enumerateResults isn't a great name - this function takes the package's Events - It rearranges these into Tests with
// subtests to make traversal of the testing structure much easier to work with
func (t *PackageResult) enumerateResults() {
	t.TestStatusResults = make(map[string]int)
	t.Tests = make(map[string]TestResult)

	// Initialize test values to zero - this should probably happen as part of an initialisation thing....
	for _, result := range events.TestStatusResults {
		t.TestStatusResults[result] = 0
	}
	for _, event := range t.Events {
		if event.TestStatusResult {
			t.TestStatusResults[event.Action] += 1
		}
		if event.Subtest {
			parentTest, _, _ := strings.Cut(event.Test, "/")
			currentTest := t.Tests[parentTest]
			currentTest.Subtests[event.Test] = TestResult{TestStatusResult: event.Action}
			t.Tests[parentTest] = currentTest
		} else {
			currentTest := t.Tests[event.Test]
			currentTest.TestStatusResult = event.Action
			if currentTest.Subtests == nil {
				currentTest.Subtests = make(map[string]TestResult)
			}
			t.Tests[event.Test] = currentTest
		}
	}
}

// GetTestResults is currently the function which runs 'go test' and captures the output.  Right now it also then calls
// the parse of that output *and additionally* re-arranges that output into a more useful format.  The enumeration of
// results into a more useful format should really be put in a different function...
func GetTestResults(testDirectories []string) (TestingResults, int) {
	var testingResults TestingResults
	var packageResults []PackageResult
	var exitCode int
	var output []byte
	coverageRegexp, _ := regexp.Compile("(?:^|\t)coverage: (.+)\n$")

	testDirectories = cleanDirectories(testDirectories)

	// TODO: Support arguments?
	for _, directory := range testDirectories {
		testCommand := exec.Command("go", "test", "-json", "-count=1", "./...", "-cover")
		testCommand.Dir = directory
		testOutput, err := testCommand.CombinedOutput()
		output = append(output, testOutput...)
		// It may seem odd to not care about the error output here, but we are trying to capture the test output here - if we fatal error because
		// the process reported an exit code then we may not correctly interpret the test output.

		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
			println("Tests exited with code error:", ee.ExitCode()) // ran, but non-zero exit code
		} else if err != nil {
			// 'go test' never ran (e.g. the directory doesn't exist), which must not count as a pass
			exitCode = 1
			output = append(output, fmt.Sprintf("could not run tests in %q: %v\n", directory, err)...)
		}
	}

	allEvents, nonTestOutput := events.ParseTestOutput(string(output))

	reportedBuilds := make(map[string]bool)

	// TODO: Move this loop to a different function
	for _, event := range allEvents {
		if event.PackageLevel && event.TestStatusResult {
			var thisPackageEvents []events.TestEvent
			var thisPackageLevelEvents []events.TestEvent
			var coverage string
			if event.FailedBuild != "" {
				thisPackageLevelEvents = buildOutput(allEvents, event.FailedBuild)
				reportedBuilds[event.FailedBuild] = true
			}
			for _, eventSubIterator := range allEvents {
				// Grab package events
				if eventSubIterator.Package == event.Package && !eventSubIterator.PackageLevel {
					thisPackageEvents = append(thisPackageEvents, eventSubIterator)
				} else if eventSubIterator.Package == event.Package && eventSubIterator.PackageLevel {
					thisPackageLevelEvents = append(thisPackageLevelEvents, eventSubIterator)
				}

				// Try to grab the coverage figure for the package
				if eventSubIterator.Package == event.Package && !eventSubIterator.TestStatusResult {
					if coverageRegexp.MatchString(eventSubIterator.Output) {
						matches := coverageRegexp.FindStringSubmatch(eventSubIterator.Output)
						coverage = matches[1]
					}
				}
			}
			packageResult := PackageResult{event, thisPackageLevelEvents, thisPackageEvents, coverage, nil, nil}
			packageResult.enumerateResults()
			packageResults = append(packageResults, packageResult)
		}

	}
	// Build output which no package claimed must still be shown somewhere
	for _, event := range allEvents {
		if event.Action == "build-output" && !reportedBuilds[event.ImportPath] {
			nonTestOutput += "\n" + strings.TrimSuffix(event.Output, "\n")
		}
	}
	testingResults.getModuleName(testDirectories) // TODO: This should be called automatically when this object is instantiated.
	testingResults.PackageResults = packageResults
	testingResults.NonTestOutput = nonTestOutput
	return testingResults, exitCode
}
