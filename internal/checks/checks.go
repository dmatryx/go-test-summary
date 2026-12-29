// Package checks runs the static checks which accompany the tests
package checks

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Result struct {
	Directory string
	Name      string
	Passed    bool
	Output    string
}

// Options selects the checks to run
type Options struct {
	Tidy   bool
	Format bool
	Vet    bool
	// Govulncheck is the path to the govulncheck binary, or "" to skip it
	Govulncheck string
}

// Static runs the checks which don't need the tests, for one directory
func Static(directory string, options Options) []Result {
	var results []Result
	if options.Tidy {
		results = append(results, run(directory, "go mod tidy", "go", "mod", "tidy", "-diff"))
	}
	if options.Format {
		results = append(results, format(directory))
	}
	if options.Vet {
		results = append(results, run(directory, "go vet", "go", "vet", "./..."))
	}
	return results
}

// Vulnerabilities runs govulncheck for one directory, if selected
func Vulnerabilities(directory string, options Options) []Result {
	if options.Govulncheck == "" {
		return nil
	}
	return []Result{run(directory, "govulncheck", options.Govulncheck, "./...")}
}

// run executes a command in directory, streaming its output to the job log
func run(directory, name, command string, args ...string) Result {
	var output bytes.Buffer
	log := io.MultiWriter(os.Stdout, &output)
	fmt.Printf("== %s (%s)\n", name, directory)

	cmd := exec.Command(command, args...)
	cmd.Dir = directory
	cmd.Stdout, cmd.Stderr = log, log
	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(log, "%s failed: %v\n", name, err)
	}
	return Result{Directory: directory, Name: name, Passed: err == nil, Output: output.String()}
}

// format fails when gofmt lists any file, as gofmt itself exits successfully in that case
func format(directory string) Result {
	// Use the gofmt which belongs to the directory's toolchain
	goroot := exec.Command("go", "env", "GOROOT")
	goroot.Dir = directory
	root, err := goroot.Output()
	if err != nil {
		return Result{Directory: directory, Name: "gofmt", Output: fmt.Sprintf("could not locate gofmt: %v\n", err)}
	}
	result := run(directory, "gofmt", filepath.Join(strings.TrimSpace(string(root)), "bin", "gofmt"), "-l", ".")
	if result.Passed && result.Output != "" {
		result.Passed = false
		result.Output = "Not gofmt-formatted:\n" + result.Output
	}
	return result
}
