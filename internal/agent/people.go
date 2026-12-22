package agent

// People is how Claude brings people onto the project and off it, gives
// them access, adds contacts and changes a name, spoken to the person at the
// keyboard, person, or, where person is "", as no one the record knows, as
// ledger agent people prints it.
func People(person string) string { return spoken(people, person) }

// people is written for Claude, who reads it only in the rare session that
// changes who works on the project, as the practice says. Its examples are
// entries ledger add accepts, in order, on a record holding the contact
// counsel, a session file for today with the heading billing, and open
// question Q9fz2c.
const people = `# People

This is for the rare session that changes who works on the project: someone joining, a second machine, access to an encrypted record, a contact, someone leaving, or a name changing. The practice in ` + "`ledger agent`" + ` says when to read it. Most sessions need none of it.

## People and contacts
- People use Ledger: they join, and talk with Claude in sessions of their own. Contacts are those outside it whose answer or word the record carries, such as counsel, an accountant, a supplier or a partner.
- Each is an id with a name as its label, listed in .ledger/people.toml: a person's id starts with p, as p4tq8n, and a contact's with c. Ledger prints the current name wherever it names them, history included, so a name changes in one place.
- Each machine knows its person by ledger.person in the global git config, one id for every project. The person at the keyboard is the one of the people holding that id.
- People are added only by joining, each on a machine of their own: that is how a machine comes to know its person. Never add one to people.toml by hand.
- A contact never becomes a person. Someone outside Ledger who starts using it joins under a name of their own, and the contact stays as it is.

## Onboarding the person at the keyboard
When the summary says to onboard first, this machine's person isn't one of the project's people. Every entry names who said it, so record nothing until they've joined.
- Ask their name, offering the people the summary lists, or someone new. The name is how the record shows them to everyone, so take whatever name they give.
- Run ` + "`ledger join --name NAME`" + ` yourself. They type no command, as with setup.
- If it staged anything, commit what it names, and push, so the others see them. If it changed nothing, there is nothing to commit.
- Then run ` + "`ledger agent`" + ` again, and ` + "`ledger agent spec`" + ` and ` + "`ledger agent entries`" + ` if you had read them: each is worded for the person at the keyboard, and now speaks to them by name.
- If the summary's onboard line is followed by a fix line, git's config holds a ledger.person that isn't a person's id. The fix changes their git config, so ask {person} before you run it, then join.
- If they are one of the people listed, they are on a machine new to them: see the next section.
- When a second person joins a project whose record isn't encrypted and whose remote, origin, is on GitHub, offer {person} ` + "`ledger github on`" + `, which checks each pull request, as ` + "`ledger agent encryption`" + ` says. On an encrypted record, it waits for the grant, below.

## A second machine
- Someone already one of the people joins on a new machine by their own name: the machine takes their id, and people.toml doesn't change.
- If the machine already knows another id, from another project, join refuses, and its fix sets ledger.person to their id in this repository alone. Ask {person} first, then run it.
- In an encrypted project, a key opens the record only on a machine holding it. A person keeps one key, so where their access file or request is for a key on another machine, join makes no key, and says to bring that key here. Never make them another: a second key gets no access.
- {Person} brings the key across, by a way they choose, such as a password manager. ` + "`ledger key list`" + ` on the other machine names it. Once it is in this machine's keys folder, the record opens. The key's file name is theirs to choose: what links it to the project is its public key, in their access file.

## Access asked for and granted
- In an encrypted project, joining asks for access: join uses their key, or makes one named for them, and writes .ledger/access/<their id>.request, holding only its public key. Commit it and push. A request opens nothing.
- Someone with access grants it. Once they pull the request, their summary says the person is waiting for access, and gives the command, ` + "`ledger access add NAME`" + `.
- Run it only once {person} says to: whoever is granted reads everything the record holds, from its first encrypted line. Then commit .ledger/access/ and push. Once the person who asked pulls it, the record opens on their machine by itself.
- Once a grant gives a second person access, on a project whose remote, origin, is on GitHub, offer {person} ` + "`ledger github on`" + `, which checks each pull request, as ` + "`ledger agent encryption`" + ` says. It changes access, so it runs here, on a machine whose key opens the record, never on the machine that asked.
- To turn a request down, once {person} says to, take it out with git rm, then commit and push.
- Turning encryption on, and every other change to who holds access, is in ` + "`ledger agent encryption`" + `.

## Contacts
- When the talk needs someone the record lacks, whose answer or word it carries, confirm their name with {person}: it is how the record shows them from then on. Then run ` + "`ledger contact add NAME`" + `, commit .ledger/people.toml and push, and carry on.
- A contact is never in "by", "for" or "agreed": those name people, or Claude, and ` + "`ledger add`" + ` refuses a contact there.
- A question someone outside Ledger answers is for a person, who carries it, with the contact to ask in "ask". ` + "`ledger list --ask NAME`" + ` lists what waits on a contact.
- An entry recording a contact's word is by the person who brought it, with the contact in "from", which shows as "by {name}, from counsel".
{"type":"question","by":"{name}","said":"billing","area":"billing","text":"Must a refund show VAT?","ask":"counsel"}
{"type":"decision","by":"{name}","said":"billing","area":"billing","title":"Refunds show VAT","text":"Each refund shows the VAT it returns.","why":"counsel: \"the law requires it.\"","from":"counsel"}

## Leaving
- When someone leaves the project, run ` + "`ledger leave NAME`" + ` once {person} says to. Their line in people.toml stays, its id and name kept, and gains the day they left. So every entry, list and summary naming them still shows their name, as "Dana (left)".
- It takes their access file and their request too, on every record, since encryption turned off keeps them. In an encrypted project, it also makes a new project key, so a person who has left reads nothing recorded after, except lines on a branch cut before they left, until it merges. Their key still opens every line sealed before, until that line changes: leaving works forward.
- Commit what it says, people.toml, and .ledger/access/ where it changed, then push.
- It refuses the person at the keyboard, whom someone else marks; a contact; Claude; and someone who has left already.
- Someone who has left holds no access file and no request. A grant from a branch cut before they left can bring one back when it merges: the check refuses it, and its fix is ` + "`ledger access remove NAME`" + `.
- Never take a person's line out of people.toml: every entry naming them needs it. The check refuses an id the record uses that people.toml doesn't list. Its fix is to put the line back as it was, with "left" if they had left; then, if they hadn't, to run ` + "`ledger leave NAME`" + `.
- Their entries stay valid, and a branch of theirs, made while they were on the project, merges as any other. No new entry names them in "by", "for" or "agreed".
- The summary lists what waits on each person who has left, as "Dana has left: ...". Bring it to {person}. Each open question goes to whoever {person} says, with an assign entry. Each of Claude's calls from their sessions waits on no one now: any person may agree it, or replace or withdraw it, as "Who speaks" in ` + "`ledger agent`" + ` says.
{"type":"assign","by":"{name}","said":"billing","ids":["Q9fz2c"],"for":"{name}"}
- Someone who comes back joins again by their name. Join refuses them until "left" is taken off their line: take it off, commit and push, then join.
- If the summary says {person} has left this project, it gives no fix. Record nothing on this machine: whether {person} comes back is for the people still on it, one of whom takes "left" off their line.

## Changing a name
- A name is changed by hand in .ledger/people.toml: there is no command for it. Change it only when {person} asks. The id never changes, so the one line is all that moves, and every output shows the new name.
- Choose a name no one else goes by: where two share a name, every command naming it refuses and asks for the id.
- Keep the file's layout: each person, contact and service on one line, with a blank line after it, and all three lists written even when empty. Git merges people.toml by union, keeping both sides' lines; the blank lines keep changes to neighbouring lines apart, so renames of two people on two branches merge cleanly. Two people added on two branches sit together, with no blank line between, until Ledger next writes the file, as at the next join or contact; a rename of each of them in that time lists both twice.

` + "```" + `toml
people = [
  { id = "p4tq8n", name = "Sam" },

  { id = "p3t6h5", name = "Dana", left = 2026-12-17 },

]

contacts = [
  { id = "c7hw2d", name = "counsel" },

]

services = [
]
` + "```" + `

- One person renamed two ways on two branches is listed twice after the merge, and every command refuses until one line is kept. Keep the line with the name they go by now, asking {person} if it isn't plain, and delete the other.
- Where either line carries "left", as a rename on one branch and a leaving on another leave them, keep one line holding both: the name they go by now, and "left" with the earlier day. Two leavings on different days get the same mend. Never drop "left": that would undo the leaving.
- Commit people.toml and push.
`
