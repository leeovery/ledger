package agent

import (
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Guidance is everything a conversation is taught of keeping the record, as
// one text: the practice's opening, the practice and each topic, spoken to
// no one, with the kinds every project has, so it changes only when Ledger
// does. The setup guide and the closing read's brief are no part of it, as
// each is printed whole for the one job it starts.
func Guidance() string {
	return strings.Join([]string{
		Opening(""), Practice(""), Spec(""), Entries("", record.DefaultKinds()),
		Merge(""), People(""), Encryption(""), Tidy(""),
	}, "\n")
}
