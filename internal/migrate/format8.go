package migrate

import (
	"github.com/leeovery/ledger/internal/settings"
)

// toFormat8 is the migration to format 8, which brings services: holders of
// access that aren't people, each listed in the people file with an access
// file of its own (D7nsx4). It adds an empty list of services to the people
// file, after the rest, and changes nothing else; a record with no people
// file, which lists no one, it leaves as it is. The format moves on so that
// a Ledger that reads the people file strictly, and knows no services, says
// to upgrade rather than refuse the list.
func toFormat8() Migration {
	return Migration{
		To: 8,
		Brings: "services: holders of access that aren't people, such as a check on GitHub, each listed in " + settings.PeopleFile +
			" under services, with an access file of its own, given with ledger service add NAME KEY and taken with ledger service remove NAME",
		Files: []string{settings.PeopleFile},
		Apply: applyFormat8,
	}
}

func applyFormat8(in Texts) (Change, error) {
	text, there := in[settings.PeopleFile]
	if !there {
		return Change{Did: "nothing to rewrite: there's no " + settings.PeopleFile + ", which lists no one"}, nil
	}
	return Change{Write: Texts{settings.PeopleFile: settings.WithServices(text)}, Did: "added an empty list of services to " + settings.PeopleFile}, nil
}
