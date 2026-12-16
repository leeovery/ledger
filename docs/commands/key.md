# `ledger key`: make the key that opens encrypted records

`ledger key new` makes your key, and `ledger key list` prints the keys you have. One key opens every encrypted record you're given access to. You make it once, then give its public key to whoever gives you access.

## Example

```sh
# Make a key named sam
ledger key new sam
```

```text
made the key sam, at /Users/sam/.config/ledger/keys/sam
its public key, to give to whoever gives you access to a record:
age1pq12carrx3vn3pjfd53zple556dsrv8trdj04xgq67w337cuk5zcst43pw4zh522tx89dpfhgp5at9yc8rsprcazlu8f3t37u4jmz7rfdmy98nxh3ge6df4jks8wjgp0q954yu0tpm7xg2zmcmuv92vqhhz2qa
keep a copy of the key itself somewhere safe: a password manager is a good place for it
set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain
```

The public key runs to about 2,000 characters, cut short here. The last line shows only if the global git config lacked Ledger's filter.

```sh
# List your keys
ledger key list
```

```text
sam age1pq12carrx3vn3pjfd53zple556dsrv8trdj04xgq67w337cuk5zcst43pw4zh522tx89dpfhgp5at9yc8rsprcazlu8f3t37u4jmz7rfdmy98nxh3ge6df4jks8wjgp0q954yu0tpm7xg2zmcmuv92vqhhz2qa
```

## Usage

```text
ledger key new NAME
ledger key list [--json]
```

| Command | What it does |
|---|---|
| `ledger key new NAME` | Makes the key `NAME` in your keys folder, and prints its public key |
| `ledger key list` | Prints each key in your keys folder, by name, with its public key |

| Flag | What it does |
|---|---|
| `--json` | With `list`, prints each key's name and public key as JSON |
| `--help` | Prints the help of each |

## The keys folder

Your keys live in the keys folder, one file a key, readable by you only. Ledger tries each key there whenever it opens a record:

| If | The keys folder is |
|---|---|
| `XDG_CONFIG_HOME` is set | `$XDG_CONFIG_HOME/ledger/keys` |
| Otherwise | `~/.config/ledger/keys` |

`LEDGER_KEY` adds one more key, if you set it to the whole of a key file. This suits a cloud session, which has no keys folder of your own. `ledger key list` prints that key last, named `LEDGER_KEY`. A file in the folder that holds no key Ledger can use is named on stderr, with why.

## The filter in the git config

`ledger key new` also sets up the machine. It adds Ledger's filter to the global git config, if it isn't there:

```text
[filter "ledger"]
	process = '/opt/homebrew/bin/ledger' filter
	required = true
[diff "ledger"]
	textconv = cat
```

Git then runs `ledger filter`, which seals each line of an encrypted record when git stores it. The filter opens each line again when git checks the file out. `ledger key new` refuses, making no key, if the `ledger` first on the PATH isn't the one you ran. A command that reads an encrypted record, such as `ledger list`, adds the filter too if it's missing.

## Exit codes

| Code | When |
|---|---|
| 0 | Made, or listed |
| 1 | Refused, such as a name the keys folder holds already |
| 2 | A flag or argument it can't read |

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger access`: choose who can read the record](access.md)
- [The record is locked on this machine](../troubleshooting/record-locked.md)
