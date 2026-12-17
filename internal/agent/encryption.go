package agent

// Encryption is how Claude turns encryption on and changes who holds access
// to an encrypted record, spoken to the person at the keyboard, person, or,
// where person is "", as no one the record knows, as ledger agent encryption
// prints it.
func Encryption(person string) string { return spoken(encryption, person) }

// encryption is written for Claude, who reads it only when the person at
// the keyboard asks to encrypt the record or to change who holds access, as
// the practice says. Keeping an encrypted record needs none of it.
const encryption = `# Encryption

This is for the rare session that turns encryption on, changes who holds access to an encrypted record, sets up a service or the check on GitHub, or finds the record locked. The practice in ` + "`ledger agent`" + ` says when to read it. Keeping an encrypted record day to day needs none of it: the record is plain on disk, and you keep it as usual.

## What encryption does
- An encrypted record is sealed in git, line by line, and plain on disk on every machine with a key. Git stores each line of .ledger/ as a sealed line, starting L1: and the id of the project key that sealed it. A one-line edit changes one stored line.
- Ledger's filter seals each line as git stores it, and opens it as git checks it out. On a machine with a key, the files, git diff and git log -p all read plain.
- .ledger.toml, .ledger/people.toml, .ledger/.gitattributes, the access files and the requests stay plain, so a machine with no key can still see who the people are, and join.
- It hides each line's text, not the record's shape: anyone who can clone still sees the file names, how many lines each has, which lines are equal, and the commit messages.
- It starts at the commit that turns it on. Commits from before stay plain in history, as does any branch cut before it: Ledger never rewrites history.
- There are two kinds of key:
  - A person's key, made by ` + "`ledger key new NAME`" + ` or by joining, lives in their keys folder, ~/.config/ledger/keys, or $XDG_CONFIG_HOME/ledger/keys where that is set: one file a key, readable by them alone. One key opens every record they have access to. They give out only its public half. Its name is its file's name, and links it to nothing.
  - A project key seals one record's lines. The ring is every project key the record has had, newest last: new lines seal with the newest, and each older key still opens the lines it sealed. A person's access file, .ledger/access/<their id>, holds their public key, then the ring, encrypted so only their key opens it.

## Turning it on
Only when {person} asks.
- The record must be at the format this Ledger writes: if a command names ` + "`ledger migrate`" + `, migrate first, as the practice says.
- If ` + "`ledger key list`" + ` shows no key, run ` + "`ledger key new NAME`" + `, naming it as {person} likes, such as their first name in lower case. It prints the public key, and says to keep a copy of the key itself somewhere safe. Pass that on to {person}: a key lost with no one else holding access leaves the record sealed for good.
- Run ` + "`ledger encrypt on`" + `, with --key NAME where the keys folder holds several. It makes the project key, writes an access file for {person}, adds the filter's lines to .ledger/.gitattributes, sets encrypt = true in .ledger.toml, and stages .ledger/ again, encrypted.
- Commit what it staged, .ledger.toml and .ledger/, as one commit, then push.
- If the check on GitHub was set up while the record was plain, ` + "`ledger encrypt on`" + ` says so: the check reads no entries until it has a key. Offer {person} ` + "`ledger github on`" + ` again, which gives it one, as "The check on GitHub" says.
- Every other person's checkout is locked once they pull it. Their summary says so, and its fix line has Claude join for them, which asks for access with their key, or one it makes. Grant each request as "Who holds access" says.
- ` + "`ledger encrypt off`" + ` keeps the record plain in git again, only when {person} asks. It cuts each access file to its public key, kept for when encryption is turned on again. Commit and push what it staged. History keeps the sealed lines.

## Who holds access
Change it only when {person} says to. Each command stages .ledger/access/ and commits nothing: commit it and push, on the default branch.
- ` + "`ledger access add NAME`" + ` grants the request of one of the people: the summary names each one waiting, with this command. Whoever is granted reads everything the record holds, history included.
- ` + "`ledger access add NAME KEY`" + ` gives access to one of the people who hasn't asked, for the public key they give. Ledger gives access to no contact, and to no Claude: Claude works with the key of the person at the keyboard.
- Someone leaving the project leaves with ` + "`ledger leave NAME`" + `, which takes their access too, as ` + "`ledger agent people`" + ` says. A person who has left reads nothing recorded after, except lines on a branch cut before they left, until it merges.
- Someone who has left holds no access file and no request. While one is there, as a grant merged from a branch cut before they left brings back, the check refuses it, and so does every other change of access, ` + "`ledger leave`" + ` and ` + "`ledger encrypt on`" + ` among them. The fix is ` + "`ledger access remove NAME`" + `, which takes it, with a new project key.
- ` + "`ledger access remove NAME`" + ` takes access from someone who stays one of the people, as when their key has leaked. It deletes their access file and makes a new project key for everyone left. It refuses the last access file of the people, which would lock everyone out: a service's never counts.
- ` + "`ledger access rotate`" + ` adds a new project key, removing no one, as when a project key may have leaked.
- Removing and rotating work forward. Nothing is sealed again: a key taken off still opens every line sealed before, until that line changes.
- New lines seal with a new project key here at once, and on other machines once the commit reaches the default branch and they fetch it. So commit and push a change of access straight away.
- When git stops a merge on a conflict in the access files, or Ledger refuses a merge for access changed on both sides, run ` + "`ledger access rotate`" + `, then commit the merge.
- Merge a branch with access changes with git merge, on a machine with Ledger's hooks, one branch at a time. Not caught: a rebase, a cherry-pick, a squash merge, and a merge made on a host, such as a pull request's merge button, unless the check on GitHub is on and required.
- A change of access committed here, behind the remote, is brought up to date with a merge, ` + "`git pull --no-rebase`" + `, never a rebase. A rebase most often locks someone out: a grant replayed onto a rotate locks the ring from before it, short of the new key. More rarely, it leaves someone who has left holding the newest key.
- A request opens nothing until it is granted, even if encryption is turned off and on again. To turn one down, take it out with git rm.
- ` + "`ledger access list`" + ` prints who holds access, and each request.

## Services
- A service holds access without being a person: a check on GitHub, or any other system that reads the record. It is listed in .ledger/people.toml under services, with an id starting with s, and holds an access file of its own. It is never the person at the keyboard, never offered when onboarding, and never named in an entry.
- ` + "`ledger service add NAME KEY`" + ` lists one and gives its public key access, only when {person} asks. Its private key lives wherever that system keeps its secrets, and reaches Ledger as LEDGER_KEY.
- ` + "`ledger service remove NAME`" + ` takes its access and makes a new project key. Its line stays, marked removed, and ` + "`ledger service add`" + ` with its name brings it back. A service's access file never counts as the people's last.
- Commit and push what either stages, on the default branch.

## The check on GitHub
- ` + "`ledger github on`" + ` writes .github/workflows/ledger.yml, which runs ` + "`ledger check`" + ` on each pull request, at the commit merging it would make, and on each push to the default branch, judging every commit each brings. Run it only when {person} asks, or agrees when offered.
- It needs the remote, origin, on GitHub, or ` + "`--repo OWNER/NAME`" + ` where origin reaches GitHub through an ssh host alias. On an encrypted record it also needs a machine whose key opens the record, and gh signed in as someone who can set the repository's secrets: it lists the service GitHub checks, gives it a key made in memory, and stores that key only as the repository's LEDGER_KEY secret. No file holds the key, and GitHub never shows it again.
- Commit and push what it staged. Then pass on its last line to {person}: making the check required, with branches up to date before merging, is theirs to do, in the repository's settings on GitHub. A squash merge or a rebase merge makes a commit the check never judged, so only a branch up to date keeps the crossing rule.
- Running it again rewrites the workflow alone, at this Ledger's version. ` + "`ledger migrate`" + ` rewrites that version too, so the check reads the record's format.
- To give the check a new key, run ` + "`ledger github off`" + `, then ` + "`ledger github on`" + `.
- ` + "`ledger github off`" + ` takes the workflow out, removes the service, and deletes the secret. Commit and push what it staged. Then pass on its last line to {person}: the check comes out of the default branch's required checks, or every pull request after waits on a check that never reports.
- A pull request from a fork gets no secrets, so its check reads no entries, and judges only what stays plain: the people, the access files, the files' names, and access changed on both sides of a merge.
- Anyone who can change the repository's workflows can use the secret to read the record.

## A record locked on this machine
The record is locked when a line holds a project key no key here opens. The summary says so and leaves out what the record holds; commands that write refuse, and commands that read show what they can. Tell {person}, record nothing, and do what the fix line says. It follows where their access stands:
- "joining asks for access too": they haven't joined. Onboard them, as ` + "`ledger agent people`" + ` says, and joining asks.
- "ledger join --name NAME asks for access": they are one of the people, with neither an access file nor a request. Run it, commit the request, push, and tell {person} that someone with access grants it.
- "your request ... waits on someone with access": nothing more to do here. Tell {person} who can grant it. Once they pull the grant, the record opens.
- "... is for a key on another machine: bring that key into ...": their key is elsewhere. {Person} brings it into this machine's keys folder; never make another.
- "isn't made yet: ... mkdir -m 700 -p ...": the keys folder is missing. Joining makes it with a key; make it by hand only to bring a key in.
- "its migration waits on someone with access": the record is at an older format, and only a machine that opens it can migrate it. Someone with access runs ` + "`ledger migrate`" + `, commits and pushes; then join here.
- "your access opens here, but lacks key ...": a change of access on another branch crossed theirs, as when a grant is rebased onto a rotate. Someone with access runs ` + "`ledger access rotate`" + `, which locks every key they hold for {person}, commits and pushes; once {person} pulls it, the record opens.
If the summary says this machine's person has left, it gives no fix for access: no one who has left is given access. Tell {person}, and record nothing.
Once access arrives, any ledger command that reads the record checks out again, plain, the files a checkout left sealed.

## A cloud session
A cloud session has no keys folder. LEDGER_KEY, set to the whole of a key file, gives Ledger one more key beside the keys folder, and ` + "`ledger key list`" + ` names it LEDGER_KEY. {Person} sets it as a secret in the cloud environment's settings, never in a file in the repository, and never on a command line.

## The filter in the git config
Git seals and opens the record through Ledger's filter, set in the global git config:

` + "```" + `
[filter "ledger"]
	process = '/opt/homebrew/bin/ledger' filter
	required = true
[diff "ledger"]
	textconv = cat
` + "```" + `

- ` + "`ledger key new`" + ` sets it where it is missing, and so does any ledger command that reads or writes an encrypted record. It names the ledger it was set by, by its path.
- A machine without Ledger runs no filter and no hooks, so it can commit plain lines. The next commit on a machine with Ledger is refused until they are sealed again: follow the refusal's fix. History keeps the plain lines of any commit already pushed.
- Never edit or remove the filter by hand.

## What never goes in the repository or on a command line
- A key file, or what it holds: never committed, never written under the repository, never pasted into the chat, and never typed into a command, where shell history keeps it. Set LEDGER_KEY in the environment, never as part of a command.
- Only a public key goes on a command line, as ` + "`ledger access add NAME KEY`" + `.
- A project key is never handled by hand: it lives in the ring, in each access file, encrypted.
- A commit or push holding a plain line in an encrypted record is refused. Mend it as its fix says; never get past the hooks.
`
