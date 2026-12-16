package migrate

// toFormat5 is the migration to format 5, which adds encrypting the record
// (D100). It rewrites nothing: the format moves on so that a Ledger too old
// to know the encrypt setting says to upgrade, rather than refuse a setting
// it doesn't know.
func toFormat5() Migration {
	return Migration{
		To: 5,
		Brings: "the encrypt setting: a project may keep its record encrypted in git, each line on its own, " +
			"and plain on disk on every machine with a key",
		Apply: applyFormat5,
	}
}

func applyFormat5(Texts) (Change, error) {
	return Change{Did: "nothing to rewrite"}, nil
}
