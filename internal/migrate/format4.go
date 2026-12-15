package migrate

// toFormat4 is the migration to format 4, which adds the withdraw entry
// (D98). It rewrites nothing: the format moves on so that a Ledger too old
// to read a withdraw says to upgrade, rather than call the log broken.
func toFormat4() Migration {
	return Migration{
		To: 4,
		Brings: "the withdraw entry: an entry recorded too soon, or saying what wasn't said, leaves force with nothing in its place, " +
			"and a question it answered opens again",
		Apply: applyFormat4,
	}
}

func applyFormat4(Texts) (Change, error) {
	return Change{Did: "nothing to rewrite"}, nil
}
