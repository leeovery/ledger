// Package githookstest fakes what git says of Ledger's git hooks, for the
// tests of the code that reads them through githooks.
package githookstest

import (
	"strings"

	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
)

// Probe is how githooks asks git whether it runs hooks set in its config,
// and Entries how it reads Ledger's entries there.
const (
	Probe   = "-c hook.ledger-probe.event=pre-commit -c hook.ledger-probe.command=true hook list pre-commit"
	Entries = `config --local --null --get-regexp ^hook\.ledger-`
)

// Setting is one setting as git config --null --get-regexp prints it.
func Setting(key, value string) string {
	return key + "\n" + value + "\x00"
}

// Entry is Ledger's entry for the hook as git prints it, calling the
// ledger at binary.
func Entry(hook, binary string) string {
	return Setting(githooks.Entry(hook)+".event", hook) + Setting(githooks.Entry(hook)+".command", githooks.Command(binary, hook))
}

// Ledgers are Ledger's entries for the hooks as git prints them, each
// calling the ledger at binary.
func Ledgers(binary string, hooks ...string) string {
	var out strings.Builder
	for _, hook := range hooks {
		out.WriteString(Entry(hook, binary))
	}
	return out.String()
}

// On has fake answer as a git that runs config hooks, holding Ledger's
// three entries, each calling the ledger at binary.
func On(fake *gittest.Runner, binary string) *gittest.Runner {
	return fake.Stdout(Probe, "ledger-probe\n").Stdout(Entries, Ledgers(binary, githooks.Names()...))
}
