package main

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/dmatryx/go-test-summary/internal/checks"
	"github.com/dmatryx/go-test-summary/internal/renderer"
	"github.com/dmatryx/go-test-summary/internal/results"
)

// boolInput reads a boolean input (GHA passes these as environment variables), using fallback if unset or invalid
func boolInput(name string, fallback bool) bool {
	value := os.Getenv("INPUT_" + strings.ToUpper(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		println("::warning ::Invalid format for " + name + " input value")
		return fallback
	}
	return parsed
}

func main() {
	hideUntestedPackages := boolInput("hideUntestedPackages", false)
	directories := results.CleanDirectories(strings.Split(os.Getenv("INPUT_TESTDIRECTORIES"), "\n"))

	resultsDirectory := os.Getenv("RESULTS_DIRECTORY")
	if resultsDirectory == "" {
		var err error
		if resultsDirectory, err = os.MkdirTemp("", "go-test-results"); err != nil {
			log.Fatal(err)
		}
	}
	checkOptions := checks.Options{
		Tidy:   boolInput("tidy", true),
		Format: boolInput("format", true),
		Vet:    boolInput("vet", true),
	}
	if boolInput("govulncheck", true) {
		checkOptions.Govulncheck = toolPath("GOVULNCHECK_BIN", "govulncheck")
	}

	var checkResults []checks.Result
	for _, directory := range directories {
		checkResults = append(checkResults, checks.Static(directory, checkOptions)...)
	}
	testResults, exitCode := results.GetTestResults(directories, results.Options{
		Gotestsum:        toolPath("GOTESTSUM_BIN", "gotestsum"),
		Race:             boolInput("race", true),
		ResultsDirectory: resultsDirectory,
	})
	for _, directory := range directories {
		checkResults = append(checkResults, checks.Vulnerabilities(directory, checkOptions)...)
	}
	for _, check := range checkResults {
		if !check.Passed && exitCode == 0 {
			exitCode = 1
		}
	}

	// Establish the renderer with test results, and have it output
	markdownRenderer := renderer.Renderer{TestResults: testResults, HideUntestedPackages: hideUntestedPackages, Checks: checkResults}
	markdownRenderer.Render()

	os.Exit(exitCode)
}

// toolPath is where the action built a tool, otherwise whatever is on the PATH
func toolPath(variable, name string) string {
	if path := os.Getenv(variable); path != "" {
		return path
	}
	return name
}
