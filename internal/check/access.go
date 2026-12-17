package check

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/settings"
)

// accessFindings are what the subject's .ledger/access holds against it,
// from format 7, when each file there is named by the id of one of the
// people, alone for their access file, or with ".request" for their
// request (D34w9t): a commit before it, read through the migrations, keeps
// its access files as it named them. Dotfiles are passed over. It refuses a
// file named as no one's access file or request, the access file of
// someone who isn't one of the people, a folder, a file that
// isn't what its name says, a request holding a ring, and an encrypted
// record with no access file, which no key would open, a request opening
// nothing. A request beside its person's access file asks for nothing, and
// is reported. The names are read whether the record is locked here or
// not, as they and the requests are plain.
func accessFindings(v subjectView) (problems, reports []Finding, err error) {
	if v.format < settings.PeopleFormat {
		return nil, nil, nil
	}
	names, folders := accessNames(v.tree.Files())
	listed := access.Entries(names, v.p.Rules().People, v.p.Settings)
	problems = append(faultsFound(listed.Refused()), folders...)
	locks := false
	for _, e := range listed.Entries {
		locks = locks || !e.Request
		data, err := fs.ReadFile(v.tree, e.Path())
		if err != nil {
			return nil, nil, err
		}
		if _, fault, ok := access.Read(e, data, v.p.Settings); !ok {
			problems = append(problems, faultsFound([]access.Fault{fault})...)
		}
	}
	if v.p.Settings.Encrypt && !locks {
		problems = append(problems, Finding{
			File: access.Dir,
			Text: "holds no access file, and the record is encrypted, so no key would open what is sealed from now on, a request opening nothing; " +
				"where an access file is here but not staged, stage it with git add .ledger/access; otherwise bring one back from a commit that holds it, as git checkout COMMIT -- .ledger/access/ID does",
		})
	}
	return problems, faultsFound(listed.Answered), nil
}

// accessNames are the names of the files directly in .ledger/access among
// files, paths from the repository's root, and a problem for each folder
// there not passed over, as it holds only files.
func accessNames(files []string) ([]string, []Finding) {
	var names []string
	var folders []Finding
	for _, f := range files {
		rel, ok := strings.CutPrefix(f, access.Dir+"/")
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(rel, "/")
		folder := access.Dir + "/" + name
		switch {
		case !nested:
			names = append(names, name)
		case access.Ignored(name) || slices.ContainsFunc(folders, func(found Finding) bool { return found.File == folder }):
		default:
			folders = append(folders, Finding{
				File: folder,
				Text: "is a folder, and .ledger/access holds only access files and requests; take it out with git rm -r " + folder,
			})
		}
	}
	return names, folders
}

// faultsFound are faults as findings, each naming its file.
func faultsFound(faults []access.Fault) []Finding {
	out := make([]Finding, len(faults))
	for i, f := range faults {
		out[i] = Finding{File: f.Path, Text: f.Why + "; " + f.Fix}
	}
	return out
}
