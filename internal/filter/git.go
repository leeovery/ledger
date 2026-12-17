package filter

import (
	"path"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Driver is the filter's name, in git's config and the record's attributes.
const Driver = "ledger"

// Attributes are the lines an encrypted record's attributes hold beside the
// union lines: every file under .ledger/ goes through the filter, as
// written, with no line endings changed, so a machine changing them never
// sees a stored line it can't tell is one; but the attributes themselves,
// the access files and the people file, which git keeps as they are, so a
// machine with no key can ask for access and join.
func Attributes() []byte {
	return []byte("* filter=" + Driver + " diff=" + Driver + " -text\n" +
		path.Base(attributes.File) + " -filter -diff\n" +
		path.Base(access.Dir) + "/** -filter -diff\n" +
		path.Base(settings.PeopleFile) + " -filter -diff\n")
}

// Seals reports whether the filter seals the file at p, from the
// repository's root, as Attributes send it through: a file under .ledger/,
// but the access files, and any .gitattributes or people file, at any
// depth, as a pattern with no slash matches a name in every folder.
func Seals(p string) bool {
	base := path.Base(p)
	return strings.HasPrefix(p, record.Dir+"/") && base != path.Base(attributes.File) && base != path.Base(settings.PeopleFile) &&
		!strings.HasPrefix(p, access.Dir+"/")
}

// ProcessKey is the setting in git's config naming the ledger git runs as
// the filter.
const ProcessKey = "filter." + Driver + ".process"

// Setting is a setting in git's config.
type Setting struct {
	Key, Value string
}

// GitConfig are the settings in the global git config that run the filter.
// Git runs ledger filter, the ledger at binary, once for each git command
// that needs it; it fails, rather than store a file the filter refused; and
// its diffs read through cat, as git hands textconv the file already
// opened. cachetextconv is never set: it would keep plain text in git.
func GitConfig(binary string) []Setting {
	return []Setting{
		{Key: ProcessKey, Value: githooks.Quote(binary) + " filter"},
		{Key: "filter." + Driver + ".required", Value: "true"},
		{Key: "diff." + Driver + ".textconv", Value: "cat"},
	}
}
