package events

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

type TestEvent struct {
	Time    time.Time
	Action  string
	Package string
	Test    string
	Elapsed float64
	Output  string
	// ImportPath identifies build events, and FailedBuild links a failed package to them
	ImportPath  string
	FailedBuild string

	Subtest          bool
	PackageLevel     bool
	TestStatusResult bool
	Cached           bool
}

var TestStatusResults = []string{
	"pass",
	"fail",
	"skip"}

func ParseTestOutput(output string) ([]TestEvent, string) {
	var events []TestEvent
	var nonTestOutput []string
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		var event TestEvent
		if len(line) > 0 {
			err := json.Unmarshal([]byte(line), &event)
			if err != nil {
				nonTestOutput = append(nonTestOutput, line)
				println(line)
				continue
			}
			if event.Test == "" {
				event.PackageLevel = true
			}
			if strings.Contains(event.Output, "\t(cached)") {
				event.Cached = true
			}
			if strings.Contains(event.Test, "/") {
				event.Subtest = true
			}
			// Exact match only: "build-fail" is not a test result
			event.TestStatusResult = slices.Contains(TestStatusResults, event.Action)
			events = append(events, event)
		}
	}
	return events, strings.Join(nonTestOutput, "\n")
}
