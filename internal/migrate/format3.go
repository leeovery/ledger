package migrate

// toFormat3 is the migration to format 3, which adds the keep entry (D78,
// D79). It rewrites nothing: the format moves on so that a Ledger too old to
// read a keep says to upgrade, rather than call the log broken.
func toFormat3() Migration {
	return Migration{
		To:    3,
		Apply: applyFormat3,
	}
}

func applyFormat3(Texts) (Change, error) {
	return Change{Did: "nothing to rewrite: format 3 adds the keep entry, which says an affected entry still holds"}, nil
}
