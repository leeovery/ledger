// Package github sets up the check on GitHub: a workflow that runs ledger
// check on each pull request, and on each push to the default branch, and,
// on an encrypted record, the service it runs as, whose private key is kept
// only as the repository's secret (D4frpr, D6863s).
package github

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
)

const (
	// WorkflowPath is where the workflow is, from the repository's root.
	WorkflowPath = ".github/workflows/ledger.yml"
	// ServiceName is the service the check runs as, on an encrypted record.
	ServiceName = "GitHub checks"
	// SecretName is the repository's secret holding the service's private
	// key, which the workflow gives the check as LEDGER_KEY.
	SecretName = "LEDGER_KEY"
	// CheckName is the check the workflow runs, as branch rules name it.
	CheckName = "ledger"
)

// marker begins a workflow Ledger wrote.
const marker = "# Written by ledger github on."

// workflow is the workflow's text: the default branch, quoted, then the
// version of Ledger it installs, its tag, fill it. A pull request is
// checked at the commit merging it would make, with every commit it brings
// since that merge's first parent, the base GitHub merged it onto, which
// the payload's base.sha may trail; a push, with every commit since the one
// it replaced.
const workflow = marker + ` It checks the design record on each pull
# request, at the commit merging it would make, and on each push to the
# default branch, with every commit each brings. ledger migrate moves
# LEDGER_VERSION on with the record's format, and ledger github off takes
# this file out.
name: Ledger

on:
  pull_request:
  push:
    branches: [%s]

permissions:
  contents: read

env:
  LEDGER_VERSION: %s

jobs:
  ` + CheckName + `:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/setup-go@v7
        with:
          go-version: stable
          cache: false
      - run: go install "github.com/leeovery/ledger/cmd/ledger@$LEDGER_VERSION"
      - run: ledger check --commit HEAD --since "$BASE"
        env:
          BASE: ${{ github.event_name == 'pull_request' && 'HEAD^1' || github.event.before }}
          LEDGER_KEY: ${{ secrets.` + SecretName + ` }}
`

// Workflow is the workflow's text, running on each push to branch, the
// default branch, and installing Ledger at version, a release's.
func Workflow(version, branch string) []byte {
	return fmt.Appendf(nil, workflow, strconv.Quote(branch), tag(version))
}

// tag is the git tag of Ledger's release version.
func tag(version string) string { return "v" + version }

// releases are the versions a release of Ledger goes by, its tag without
// the v: a development build goes by dev.
var releases = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

// Released reports whether version is a release's, which go install can
// fetch by its tag.
func Released(version string) bool { return releases.MatchString(version) }

// versionLine is the line of a workflow Ledger wrote naming the version it
// installs.
var versionLine = regexp.MustCompile(`(?m)^(  LEDGER_VERSION: )(\S+)$`)

// Repin is text, a workflow, installing Ledger at version instead, and
// whether that changes it: false where text is no workflow Ledger wrote, or
// installs version already.
func Repin(text []byte, version string) ([]byte, bool) {
	if !bytes.HasPrefix(text, []byte(marker)) || !versionLine.Match(text) {
		return text, false
	}
	pinned := versionLine.ReplaceAll(text, []byte("${1}"+tag(version)))
	return pinned, !bytes.Equal(pinned, text)
}
