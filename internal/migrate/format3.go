package migrate

// toFormat3 is the migration to format 3, which adds the keep entry (D78,
// D79). It rewrites nothing: the format moves on so that a Ledger too old to
// read a keep says to upgrade, rather than call the log broken.
func toFormat3() Migration {
	return Migration{
		To: 3,
		Brings: "the keep entry: where an entry the summary names as affected still holds, a keep names what it rests on now, " +
			"and the summary stops naming it",
		Apply: applyFormat3,
	}
}

func applyFormat3(Texts) (Change, error) {
	return Change{Did: "nothing to rewrite"}, nil
}
