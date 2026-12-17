package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// daliaRuiz lists Lee, and Dalia by her full name, as the people.
var daliaRuiz = strings.Replace(thePeople, `name = "Dalia"`, `name = "Dalia Ruiz"`, 1)

func TestEachPrintedCommandQuotesANameWithASpace(t *testing.T) {
	t.Run("the summary naming someone waiting for access", func(t *testing.T) {
		ours := ringOf(t)
		l := sealedLedger(t, ours, ours)
		write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), daliaRuiz)
		write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+publicKey(t)+"\n")

		_, stdout, _ := l.run(t.Context(), "", "agent")

		if want := "\nDalia Ruiz is waiting for access: ledger access add 'Dalia Ruiz'\n"; !strings.Contains(stdout, want) {
			t.Errorf("ledger agent:\n%s\nwant it to hold %q", stdout, want)
		}
	})
	t.Run("join, saying who grants the request", func(t *testing.T) {
		l := encryptedLedger(t)
		l.filterSetUp().Index(map[string]string{})
		l.unseated().git.Stdout("add -- :(top,literal).ledger/access/"+firstPerson+".request", "")

		_, stdout, stderr := l.run(t.Context(), "", "join", "--name", "Sam Okafor")

		if want := "then someone with access grants it with ledger access add 'Sam Okafor', and once you pull that"; !strings.Contains(stdout, want) {
			t.Errorf("ledger join --name 'Sam Okafor' = %q, %q; want it to hold %q", stdout, stderr, want)
		}
	})
	t.Run("access given to someone not yet one of the people", func(t *testing.T) {
		l := encryptedAndSetUp(t)

		_, _, stderr := l.run(t.Context(), "", "access", "add", "Pat Smith", publicKey(t))

		if want := "fix: Pat Smith joins first, on their own machine, with ledger join --name 'Pat Smith', which asks for access; then grant it with ledger access add 'Pat Smith'\n"; !strings.HasSuffix(stderr, want) {
			t.Errorf("ledger access add 'Pat Smith' KEY: stderr %q, want it ending %q", stderr, want)
		}
	})
	t.Run("add, naming a contact the people don't list", func(t *testing.T) {
		l := newLedger(t)

		_, _, stderr := l.run(t.Context(), entry("question", "by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q("Which key?"), "ask", q("the accountant")), "add")

		if want := "add them with ledger contact add 'the accountant'"; !strings.Contains(stderr, want) {
			t.Errorf("ledger add asking the accountant: stderr %q, want it to hold %q", stderr, want)
		}
	})
}
