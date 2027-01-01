# The quorum releases it reads

The platform reads a result with the contracts of the release of quorum that wrote it: the JSON Schemas of a result and of its public view, and the inert-text vectors, vendored by release with the SHA-256 of each file. From 0.22.0 it also holds the schema of a panel suite, which [the cases it writes for `quorum bench`](../20-using/34-blind-labels-and-exports.md#exporting-the-labels-for-quorum-bench) are held to. They are embedded in the binary and checked when the platform starts. **No contract is fetched while the platform runs**, the platform never imports quorum's code and never runs quorum: a result is a file, read with the files of the release its `meta.version` names, or of the last patch held before it.

## The releases read

| Release | Family | Files |
| --- | --- | --- |
| 0.18.0 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json` |
| 0.19.0 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json` |
| 0.20.0 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json` |
| 0.21.0 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json` |
| 0.21.1 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json` |
| 0.22.0 | `v1` | `result.schema.json`, `public-view.schema.json`, `inert-text.vectors.json`, `panel-suite.schema.json` |

0.18.0 is the first release the platform reads, the one that ships the contracts. 0.19.0 adds two optional fields, `meta.budgets` in the full result alone and the `slots` of a lane in `meta.concurrency` in both views, and leaves the inert-text vectors as they were: `v1` reads it, and reads the results of 0.18.0 as it did. 0.20.0 adds one optional field, `trained`, which an entry of `meta.adaptations` holds in both views, `true` when the window it records is the model's trained context and never `false`, and it bounds the keys of `meta.budgets`, and of each profile's `lenses` inside it, at 4096 characters, counted in UTF-16 units as every bound string is. It leaves the inert-text vectors as 0.19.0 had them: `v1` reads it, and reads the results of 0.18.0 and 0.19.0 as it did. 0.21.0, 0.21.1 and 0.22.0 change none of the three files a result is read with: each is the file of 0.20.0 byte for byte, so `v1` reads their results as it reads those of 0.20.0. 0.22.0 adds the fourth, `panel-suite.schema.json`, with which no result is read: the platform holds what it writes to the newest one it has. `internal/contracts/quorum/manifest.json` lists every release held, each with the digest of each of its files and its family. A family is a set of releases whose results one adapter reads: the cross-checks below are the adapter of `v1`, and a release that changes the shape of a result in a way `v1` cannot read gets a family and an adapter of its own.

When it starts, the platform says which releases it holds, on the `quorum` line of what it chose:

```text
reads results of quorum 0.18.0 to 0.22.x (6 releases held); a newer one is stored, not read, until the platform is updated
```

The `x` is every later patch of the last release held. `GET /v1/config` answers the first release held and the last, `quorum.first` and `quorum.last`, `0.18.0` and `0.22.0` here, from which the web app writes the same range.

## What the platform does with a version

A result's `meta.version` is a semantic version, or the file is no quorum result. What the platform does with it depends on where it stands among the releases held:

| The version | The platform |
| --- | --- |
| A release held | Reads it with that release's files. |
| A later patch of a release held, such as `0.22.1` when `0.22.0` is held | Reads it with the files of the last patch held before it. |
| Older than the first held | Refuses it, 422 `upload.older-release`: review again with a release the platform reads. |
| Newer than the last held, of a later minor or major | Stores it with its bytes, unread, and answers 202. It is read when the platform is updated to hold the release. |
| Between two held, and a later patch of none | Stores it unread, as a newer one: it is a release the platform does not hold. |
| With a pre-release or a build part, such as `0.19.0-rc.1` or `0.18.0+build.1` | Stores it unread, whatever it sorts against: a manifest lists no pre-release, so one is never a release the platform holds, and no update reads it. The platform says so, and does not promise a later read. |
| No semantic version, or longer than 64 characters | Refuses it, 422 `upload.not-a-result`. |

**Why a later patch is read.** A patch release of quorum changes neither the schemas of a result nor the checks its code makes: [quorum's contracts page](https://github.com/this-is-tobi/quorum/blob/main/docs/95-reference/60-contracts.md) promises it, and a test of quorum's fails a patch release whose schemas changed. So a fix of quorum is used the day it is released, with no update of the platform. The result passes the same checks as any other: one that the files of the earlier patch refuse is refused, 422 `upload.not-valid`, and is not stored. The run keeps the version that wrote it.

A result newer than what the platform reads, or between two releases held, is never refused for it and never half read: it is kept, with its exact bytes, and downloaded back the same.

## What is checked, and in what order

Each check runs when the one before passed, and nothing is stored until they all have:

1. **The size** is at most [`QUORUM_PLATFORM_MAX_RESULT_BYTES`](../20-using/40-configuration.md). The read stops at the cap plus one byte, so a body over it is refused without being read whole: 413 `upload.too-large`.
2. **The project** takes results: an archived one is 409 `project.archived`, before the bytes are read further, and again when the run's number is taken, with the project's row held, so an archive that committed in between is seen. A duplicate sent to an archived project is refused too.
3. **The digest.** The SHA-256 of the exact bytes names a run of the project already: that run is answered, 200 with `duplicate: true`, and nothing changes.
4. **JSON**, read in two passes. The first counts what the document holds, a value for each scalar, object and list, and how deep it nests, and keeps none of it: at most one value for each 32 bytes of the cap, 524 288 at 16 MiB, and 128 levels, else 422 `upload.too-complex`, before the document is decoded. The second decodes it: the bytes are one JSON document, whose numbers a double holds, else 422 `upload.not-json`, which an empty file is too.
5. **A result.** `meta.version` is a semantic version: else 422 `upload.not-a-result`.
6. **The release**, as the table above says: older is 422 `upload.older-release`, newer or unknown is stored unread and answered 202, and nothing more is checked or read of it.
7. **Not a judgment's.** A result with `meta.judged` measures the panel and not the code: 422 `upload.judged`.
8. **The schema** of the release and of the view, the public view's when `meta.view` is `public` and the result's otherwise: 422 `upload.not-valid`, at the first place it fails.
9. **The cross-checks**, which a schema cannot hold: 422 `upload.not-valid`, at the place and with the words of the rule.

**What a document costs.** A document decoded costs far more memory than its bytes, and four are read at once, which is why the first pass of the fourth check exists. Measured at the 16 MiB cap, the most a document the first pass lets through leaves live once decoded is 167 MiB, for 4,095 chains of 127 objects of one key each, 3 MiB of bytes: about ten times the cap. A list of 262,143 objects of one key, each object and its scalar two values, holds 92 MiB, one object of 524,286 keys 46 MiB, and a list of 524,287 strings of 28 bytes 33 MiB. The first pass itself keeps nothing. A deployment sizes the platform's memory from the cap it sets, a result being held in memory as its bytes, its gzip and the document decoded, for each of the four places.

**The place.** A refusal says where, and never what: its keys are written as quorum writes the places of its own refusals, an index and a key of 1 to 64 letters, digits, underscores, dollars and hyphens as they are, any other key `*`, joined with dots, as in `kept.0.votes.0.angle`. The first place is the first leaf of the validator's cause tree in the order of the places, an index as a number and a key as text, so the same file is always refused at the same place, which a map's own order would not give. A key that breaks the rule of its record's names is placed at the record.

## The checks a schema cannot hold

These are the rules of [quorum's contracts page](https://github.com/this-is-tobi/quorum/blob/main/docs/95-reference/60-contracts.md#what-code-checks) that code checks beyond the structure. Each has a test of its own, and the first to find something answers, with the smallest place:

| The check | The words after the place |
| --- | --- |
| The profile of every verdict and every gap is a key of `meta.profiles` | `must be a profile of the result` |
| A kept verdict alone has a confidence | `is held by a kept finding alone`, or `is missing: a kept finding holds a confidence` |
| A scanner's verdict names a report of its own profile | `must name a report of the finding's profile in meta.context.reports` |
| A public view's discarded verdicts are the scanner's | `is a scanner's alone: the finder's discarded findings are withheld` |
| Source ids are full commit ids of the source's `objectFormat`, a local or staged `head` possibly null | `must be a full commit id of its object format: 40 lowercase hexadecimal characters for sha1, 64 for sha256`, and `, or null when nothing is committed` for a local or staged head |
| A context document's origin, status and kind | `a document of origin repository has a path and a commit, and no other origin has either`, `a document that is missing has no bytes, no hash and no rules`, or `a document of kind rules holds rules, its count of rules, and no other kind holds rules` |
| A context report's fields by format | `is held by a coverage report alone, and by every one`, or `is held by a scanner report alone` |
| At least one profile | `holds an entry for each profile the review ran, so it is never empty` |
| A provider's record holds only the fields a review records of a provider: no base URL, origin, command, argument or key, and a header's or a query's value is the word `[redacted]` | `is no field a provider's record holds`, or `is not the shape a provider's record writes it in` |
| An `extraBody`'s bounds | `holds strings and keys of at most 64 code points`, `nests at most 4 levels of objects and arrays`, or `holds at most 64 values in each entry, each object and array counted as one` |
| At most 256 entries in a record: the providers, the profiles, a provider's record, its headers, its query, its `extraBody` and each object and list inside it, and a profile's lenses and reply budgets for votes. `meta.budgets` holds at most 256 profiles and each profile's `lenses` in it at most 256 lenses, the bound quorum's reader holds them to, which no schema states and which the platform checks in the results of every release it reads: a review never wrote more | `holds at most 256 entries` |
| Lengths in UTF-16 units, where a schema counts code points | `holds at most <n> characters, counted in UTF-16 units`, or `holds keys of at most <n> characters, counted in UTF-16 units` |
| A fingerprint's rank is at most 9007199254740991, 2^53-1, which quorum writes it as: a finding is keyed by its fingerprint, and the schema leaves the rank unbounded | `must end in a rank of at most 9007199254740991, the safe integer quorum writes` |

The provider's record is the check that matters most: `meta` is stored whole and served back, so a result that carried a key or a base URL in a provider's record is refused before it is stored. The words never hold a value of the file.

## A result stored, then read

When the platform starts, in the background and after it has begun to answer, it reads every result stored unread whose release it now reads, in the order of the runs' numbers, one run to a transaction taken with `for update skip locked`: several servers started together share the work, and a run is read once. It then makes the checks that follow the release's, a judgment's, the schema and the cross-checks, and reads the verdicts as the occurrences of the project's findings, as an upload does: [runs and history](../20-using/20-runs-and-history.md) says how.

A run that fails them is set to `refused`, with the problem's `code` and `title`, which the run view shows, and **is never read again**: its bytes stay, and are downloaded back the same. A run whose release the platform still does not read stays as it is. A run is read under the cap the platform has now: one stored under a larger cap and over this one, as a lowered `QUORUM_PLATFORM_MAX_RESULT_BYTES` leaves it, is refused as an upload over the cap is, `upload.too-large`, before its bytes are unpacked, and the first pass of the fourth check counts what it holds against the cap of now.

The reading runs again at every housekeeping tick, every 10 minutes, so that a result stored by a server that did not hold its release, as an older one does during a rolling update, is read by one that does. A run that cannot be read for no fault of its result, bytes that are no longer the ones it was stored with, a row the database refuses, or a panic of the platform's own code, is never refused as the uploader's: it is logged as an error with its project and its number, the reading goes on with the next run, and the next tick tries it again.

## A new minor, every Monday

The workflow `.github/workflows/vendor-quorum.yml` runs every Monday at 06:00 UTC, and when a maintainer starts it from the repository's Actions tab, on the default branch: the job skips a run on any other branch, which would vendor on top of it and carry its commits in the pull request. It reads the tag of quorum's latest release, matches it against one pattern (a `v` and three dot-separated numbers) before anything uses it, and then:

1. **Stops, without failing,** when `internal/contracts/quorum/` holds a release of the same minor, whose files read the results of its later patches, or when the branch `chore/vendor-quorum-<version>` exists on the remote, so that a re-run and the next week's run neither fail nor open a second pull request. A pull request closed unmerged leaves its branch, which stops the workflow until the branch is deleted.
2. **Vendors the release** with `make vendor-quorum`, and runs `gh attestation verify --repo this-is-tobi/quorum` on each file it wrote. A file with no attestation of quorum's repository fails the run before anything is committed.
3. **Runs `make generate`**, commits `feat: read quorum <version>'s results` on the branch, pushes it and opens a pull request that says what changed: the releases the platform reads before and with it.

It merges nothing. A maintainer reviews the pull request as a vendoring by hand, below, and moves in it what names the last release the platform reads: the tests, and the pages that quote the range or how many releases are held, such as the `quorum` line above.

**The token.** With the repository's secrets `APP_CLIENT_ID` and `APP_PRIVATE_KEY`, the workflow pushes and opens the pull request with the token of that GitHub App, minted once the commit exists, on this repository alone and for `contents: write` and `pull-requests: write`: the checks of the pull request run as those of any other. Without them it falls back to `GITHUB_TOKEN`, which needs the repository's setting "Allow GitHub Actions to create and approve pull requests" on, and the checks of the pull request wait for an approval of the owner, which is the review it needs anyway. The pull request says which of the two opened it.

**Until it merges**, a result of that release is stored unread, as the table above says, and is read at the next start of a platform that holds the release. The pull request says so too.

**A patch is vendored by hand,** below, when there is a reason to hold it. Quorum promises that a patch keeps the schemas of a result, and not the inert-text vectors: a vector that a patch adds reaches the platform's tests with the next minor, or when a maintainer vendors the patch.

## Vendoring a release

The workflow above does this for each new minor or major on its own. By hand, a maintainer adds a release of quorum by vendoring its contracts, once the release exists:

1. **Check the files** the release attaches. The sums come from the same release as the files, so they catch a damaged download and not a swapped one; the attestation of each file does, as a signed record that GitHub Actions in quorum's repository built it:

   ```bash
   gh release download v0.22.0 --repo this-is-tobi/quorum --pattern result.schema.json --pattern public-view.schema.json --pattern inert-text.vectors.json --pattern panel-suite.schema.json
   gh attestation verify result.schema.json --repo this-is-tobi/quorum
   gh attestation verify public-view.schema.json --repo this-is-tobi/quorum
   gh attestation verify inert-text.vectors.json --repo this-is-tobi/quorum
   gh attestation verify panel-suite.schema.json --repo this-is-tobi/quorum
   ```

2. **Vendor it**, with the release's version, which is quorum's and not this repository's:

   ```bash
   make vendor-quorum VERSION=0.22.0
   ```

   The command downloads the four files, which every release from 0.22.0 attaches, and the release's `SHA256SUMS`, checks each file against the sums, and only then writes the files under `internal/contracts/quorum/<version>/` and the release's entry in the manifest, with the digest of each file and the family `v1`. A file that does not match stops it before anything is written: `<file> does not match SHA256SUMS of quorum <version>: nothing was written`, and the exit is 1.

3. **Change the code only if the family needs it.** A release whose results `v1` reads is held with the entry alone. One that changes the shape of a result in a way `v1` cannot read gets a new family and its adapter, and its entry names the family.

4. **Run the suite.** A test recomputes the digest of every vendored file against the manifest, and another reads every fixture against the schemas. A pending result of the release is read when a server that holds it starts, or at its next housekeeping tick.

A release is held when the manifest lists it: a pre-release is never listed.

## Related

- [Your first upload](../10-getting-started/30-your-first-upload.md) — adding a project and uploading a result, and what each answer means.
- [Runs and history](../20-using/20-runs-and-history.md) — how a verdict becomes a finding of the project, and what a finding's history says of each run.
- [The API](./10-api.md) — the routes of the projects and the runs, and the problems they answer.
