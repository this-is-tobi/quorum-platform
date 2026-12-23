# The audit trail

The audit trail is the organization's record of who did what. An entry is written in the same transaction as the act it is about, so that neither is there without the other, and each entry holds the hash of its content and of the entry before it, so that a change of one shows in every one after it. This page says what an entry holds and never holds, how its hash is made, how to check the chain with a tool of your own, and what the chain does not bound.

## An entry

There is one chain an organization, in the table `audit_entries`:

| Column | Holds |
| --- | --- |
| `seq` | The entry's number, from 1 with no gap |
| `at` | When it was recorded, by the platform's clock, to the microsecond |
| `actor_type`, `actor_id` | Who acted: `person` or `ci`, with the id of the person or of the trust binding, and `rule` or `platform`, which have none |
| `action` | What was done, such as `member.role-changed` |
| `object_type`, `object_id` | What it was done to |
| `project_id` | The project it was done on, none for an act of the organization |
| `detail` | The keys of that action, and no other: codes, slugs, ids, whole numbers and hashes |
| `prev_hash`, `hash` | The chain: the hash of the entry before, 32 zero bytes for the first, and the entry's own |

**An entry never holds what a person or a model wrote at length:** no note, no claim, no code, no prompt, no token and no file. Each action has its list of keys, each key holds a text of at most 512 characters, a whole number or a yes or no, and an entry with anything else is refused, and its act with it.

**An entry names a person by the platform's id alone,** and refers to no other table: a name that changes leaves the chain whole, and what an entry names can go without the entry changing.

**The platform only adds.** The role it connects as may read an entry and insert one, and may neither update nor delete one. Two acts at once take their numbers one after the other, whichever replica they reach, and wait for each other for the time of one commit.

## The hash

An entry's hash is the SHA-256 of its canonical JSON, written as [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785) says: no space, the keys in order, and one way to write each string. It has exactly nine members: `v`, which is 1, `seq`, `at` in UTC with six decimals, `actor`, `action`, `object`, `project`, `detail` and `prev`, the hash of the entry before in lower-case hexadecimal digits. An id that is none is `null`.

This is a first entry, by a person who made another an admin:

```text
{"action":"member.role-changed","actor":{"id":"0b8f6a52-7f0e-4c1a-9a55-3f6d2b1c4e70","type":"person"},"at":"2026-01-02T03:04:05.000006Z","detail":{"from":"viewer","to":"admin"},"object":{"id":"7c1d2e3f-4a5b-4c6d-8e7f-901a2b3c4d5e","type":"person"},"prev":"0000000000000000000000000000000000000000000000000000000000000000","project":null,"seq":1,"v":1}
```

It hashes to `420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d`, which the second entry holds as its `prev`:

```text
{"action":"rules.applied","actor":{"id":null,"type":"rule"},"at":"2026-01-02T03:05:00.000000Z","detail":{"resolved":3,"unsuppressed":0},"object":{"id":"12","type":"run"},"prev":"420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d","project":"5f0c9d1e-2b3a-4d5c-8f6e-7a8b9c0d1e2f","seq":2,"v":1}
```

The second hashes to `952e2d455bebf1d15bf606b62ff0514b65df04962cb737dc1067c8671fb886a8`. A line's end is no part of what is hashed.

## Check it with a tool of your own

Nothing in the chain is secret, so a check needs the entries and a SHA-256. Read the entries with `psql`, as a role that may read the table, with the organization bound as [every read is](../95-reference/20-data-model.md#tenancy):

```bash
psql -qAt "$DATABASE_URL" > trail.jsonl <<'SQL'
do $$ begin perform set_config('app.org', (select org_id::text from deployment), false); end $$;
select json_build_object(
  'entry', json_build_object(
    'v', 1,
    'seq', seq,
    'at', to_char(at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
    'actor', json_build_object('type', actor_type, 'id', actor_id),
    'action', action,
    'object', json_build_object('type', object_type, 'id', object_id),
    'project', project_id,
    'detail', detail,
    'prev', encode(prev_hash, 'hex')),
  'hash', encode(hash, 'hex'))
from audit_entries order by seq;
SQL
```

Then compute each hash again. Every key is ASCII and every number whole, so Python's own `json` writes the canonical form:

```python
import hashlib
import json

before, number = "0" * 64, 0
for line in open("trail.jsonl", encoding="utf-8"):
    row = json.loads(line)
    entry, number = row["entry"], number + 1
    written = json.dumps(entry, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    if entry["seq"] != number:
        raise SystemExit(f"entry {number} is missing")
    if hashlib.sha256(written.encode()).hexdigest() != row["hash"]:
        raise SystemExit(f"entry {number} is not what was recorded")
    if entry["prev"] != before:
        raise SystemExit(f"entry {number} does not follow the one before it")
    before = row["hash"]
print(f"{number} entries, the chain holds, and its last hash is {before}")
```

Keep the last number and the last hash it prints somewhere the database's owner cannot write. A later chain that holds the same hash at that number holds everything before it unchanged, which is more than the chain can say of itself.

## What it does not bound

**The chain has no key.** Whoever owns the database can rewrite an entry and every hash after it, and the chain then holds. It bounds the application, whose role can only add, and a hand edit that did not compute the rest again.

**A chain cut short holds.** The entries that are left are numbered from 1 and follow one another, so the chain alone does not say that its last ones are gone: the last hash you kept does.

**It says what was done through the platform,** and nothing of what was done to the database or to the cluster beside it.

## Next

[How the platform is built](../95-reference/40-architecture.md)
