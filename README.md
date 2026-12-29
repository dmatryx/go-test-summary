# GitHub Action: `go-test-summary`

> Concept inspired heavily by `gotestsum` and GitHub blog on step summaries
> * https://github.com/gotestyourself/gotestsum
> * https://github.blog/2022-05-09-supercharging-github-actions-with-job-summaries/

This is a GitHub action to run `go test` using the json formatted output from the test operation, then parsing
and rendering the output to provide a nice summary. Injecting that into the $GITHUB_STEP_SUMMARY file (which exists as
an environment variable in GitHub runners).
If the test errors, the action will return the same exit code (and the output)

## What it runs

For each test directory: `go mod tidy -diff`, `gofmt`, `go vet`, the tests (through
[`gotestsum`](https://github.com/gotestyourself/gotestsum), with the race detector) and
[`govulncheck`](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck). Any failure fails the step, after everything has
run. The JUnit report, JSON events and coverage profile are uploaded as an artifact, and a check run shows per-test
results.

## Inputs

| Input | Default | Description |
| -     | -       | -           |
| hideUntestedPackages | `false` | Whether to minimise output for packages with no tests |
| workingDirectory | `.` | Directory to run from |
| testDirectories | `.` | Newline separated paths to test, relative to workingDirectory |
| tidy | `true` | Check that `go mod tidy` would change nothing (needs Go 1.23+) |
| format | `true` | Check gofmt formatting |
| vet | `true` | Run `go vet` |
| race | `true` | Run tests with the race detector |
| govulncheck | `true` | Fail on known vulnerabilities in code you call |
| report | `true` | Add a check run with per-test results (needs `checks: write`) |
| reportName | `Go tests` | Name of the check run |
| artifactName | `test-results-<job>-<matrix index>` | Name of the uploaded artifact. Set it if you use the action twice in a job |
| retentionDays | `30` | Days to keep the artifact |

### Matrix

To run paths in parallel, with a result for each, pass one path per matrix job. Service containers and private module
credentials are set up in your workflow, before this action.

```yaml
permissions:
  contents: read
  checks: write

jobs:
  test:
    runs-on: ubuntu-latest
    strategy:
      fail-fast: false
      matrix:
        module: [lib, api]
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: ${{ matrix.module }}/go.mod
      - uses: dmatryx/go-test-summary@v2
        with:
          workingDirectory: ${{ matrix.module }}
          artifactName: test-results-${{ matrix.module }}
          reportName: Go tests (${{ matrix.module }})
```

## Usage

Set up Go (for example with `actions/setup-go`) before this action. The action builds itself from source, downloading a
newer Go toolchain for that build if yours is older than the one in its `go.mod`.

If the summary would exceed GitHub's 1 MiB limit, it is trimmed and the output of failed packages is printed to the job
log.

### In GitHub actions
You should be able to hot-swap your existing `go test` step with usage of this GHA like so:
```diff
name: on-push-test-and-build-app

on: push

jobs:
  test-and-build-app:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        name: Checkout Repo

      - name: Setup Go
        uses: actions/setup-go@v7
        with:
          go-version-file: go.mod

-      - name: Run Go Test
-        run: go test ./...
+      - name: Go Test -> Summary
+        uses: dmatryx/go-test-summary@v2

      - name: Build
        run: CGO_ENABLED=0 GOOS=linux go build -o my-app-name .
```

### Output

Across these two images you can see how the collapseable sections will show/hide details - by default everything starts
non-expanded but can toggle at a click.

If you do not specify to hide untested packages, you will have yellow summary sections indicating packages without tests

If you have failing tests, you can dig into the tests and output to see easily what has failed

![go-test-summary-failing-verbose.png](docs%2Fgo-test-summary-failing-verbose.png)

If you have no problems at all, and have passing tests, and specify to hide untested packages you'll get a more succinct
output like this:

![go-test-summary-passing-brief.png](docs%2Fgo-test-summary-passing-brief.png)

Again, all sections can be toggled. Non-test output, tests, subtests, test output, and anything else that can be hidden
will all be hidden in an expandable section waiting for you to show what you want to see.

### If you want to run this locally for some reason
Not really designed to be run locally, but you can grab and compile the binary itself.
The program only requires one environment variable, and that's `$GITHUB_STEP_SUMMARY` - This is where the markdown file
will be output to.

It's also worth noting that the Markdown generated is GitHub Flavour Markdown, which may or may not be supported by
whatever you are trying to view it through.

## Development

### Contributions
I'm all ears, but don't be a douche and declare into the void that the project is abandoned if you don't get a response
to your issue immediately.

### Future ideas

* Provide the coverage output as a file in the repo's wiki
* Maybe re-use the feature from `go-coverage-report` below for coverage buttons

### Releases

The action builds from source when it runs, so a release is a standard GitHub release tagged from `main`.

The usage examples point at the `v2` tag, which doesn't move by itself. After publishing a `v2.x.y` release, move it:

```bash
git fetch --tags && git tag -f v2 v2.x.y && git push -f origin v2
```

### Random other references
> * https://full-stack.blend.com/how-we-write-github-actions-in-go.html#fn:8
>   * This was an interesting blog, although used javascript shims to launch their go app.
> * https://docs.github.com/en/actions/creating-actions/creating-a-composite-action
>   * GitHub docs on creating composite actions
> * https://github.com/vakenbolt/go-test-report
>   * Renders go output as html
> * https://github.com/marketplace/actions/go-coverage-report
>   * Go coverage report as an action