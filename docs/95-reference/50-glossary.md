# Glossary

The words this documentation uses in one particular way, and the acronyms it assumes you know, each with the page that says the rest. A term here means the same thing on every page; when a page seems to use one differently, the page is wrong, not the glossary.

## Terms

- **admin** — the role that holds a triager's permissions, and adds a project, reads and sets the members' roles, and reads what the platform chose. [The three roles](../20-using/30-roles-and-members.md#the-three-roles)
- **app role** — `quorum_platform_app`, the database role the platform serves as. It owns no table and has no `BYPASSRLS`, so row-level security binds it. The owner role, `quorum_platform`, migrates the schema and does nothing else. [The two roles](./20-data-model.md#the-two-roles)
- **batch** — one decision made on 1 to 100 findings at once, from the queue's bar, each finding recorded in a transaction of its own and each decision naming the batch. `Undo` takes it back with one batch for each group of findings that held the same before. [Triaging several](../20-using/10-the-queue-and-triage.md#triaging-several-a-batch)
- **chip** — the removable mark under the queue's filters for a word a link carries and no control draws: `Run #3`, `New in run #3`, `8 to 30 days old`. [The filter bar](../20-using/10-the-queue-and-triage.md#the-filter-bar)
- **claim** — what a result is in this version: the word of whoever uploaded it, not a proof of the code it names. Every run names its provenance and its uploader. [What the platform bounds](../30-security/10-the-boundary.md#what-it-does-not-bound)
- **decision** — a record a person adds to a finding on one of its axes, with a value, a reason when the value takes one, and a note. A decision is added and never changed or deleted, and each follows the one it replaces. [A decision](../20-using/10-the-queue-and-triage.md#a-decision)
- **discarded** — a verdict that reached no level, and would reach no enabled level if its failed votes were counted as keeps. Discarded findings are hidden from the queue unless asked for, and counted. [The queue](../20-using/10-the-queue-and-triage.md#the-queue)
- **expired** — what a `not-exploitable` judgement reads as 180 days after it was made: `undecided` again, so that a mitigation nobody checked since is looked at again. [When a judgement expires](../20-using/10-the-queue-and-triage.md#when-a-judgement-expires)
- **finding** — what a project keeps of a fingerprint across its runs: numbered `#1`, `#2` in the order the project meets them, with the occurrences that runs gave it, its judgement and its lifecycle. [A verdict becomes an occurrence](../20-using/20-runs-and-history.md#a-verdict-becomes-an-occurrence)
- **fingerprint** — what quorum writes to name a finding: `<16 hexadecimal characters>:<rank>`, which already holds the profile, the file, the folded category and the code of the row the verdict cites. A finding is its fingerprint within a project. [The key](../20-using/20-runs-and-history.md#the-key)
- **judgement** — the axis that says whether a finding is a real problem: `undecided`, `true`, `false` or `not-exploitable`, the last two with a reason. [Two axes](../20-using/10-the-queue-and-triage.md#the-judgement)
- **kept** — a verdict that reached a level of confidence, `high`, `medium` or `low`, by the votes that kept it. The queue shows the kept findings first. [The queue](../20-using/10-the-queue-and-triage.md#the-queue)
- **lens** — the question one vote asks of a finding. A security finding's lenses are `reachability`, `impact` and `defenses`, a code review's are `real`, `introduced` and `consequential`. [The queue](../20-using/10-the-queue-and-triage.md#the-queue)
- **lifecycle** — the axis that says whether a finding is `open` or `resolved`. A person resolves a finding, and a run that does not see it never does. [The lifecycle](../20-using/10-the-queue-and-triage.md#the-lifecycle)
- **nonce** — a random value that the content security policy and the tags of the page share, new for each response of the shell, so that a script an attacker puts in a page does not run. [The nonce](../30-security/30-sign-in.md#the-nonce)
- **occurrence** — one verdict of one run, kept as the result wrote it, of the finding that has its fingerprint. A finding has an occurrence for each run that listed it. [A verdict becomes an occurrence](../20-using/20-runs-and-history.md#a-verdict-becomes-an-occurrence)
- **one-time code** — the code the platform prints on its console to sign in the local admin on one machine: twelve characters, good for ten minutes and for one sign-in. [The code](../10-getting-started/10-try-it-on-one-machine.md#the-code)
- **organization** — what a deployment serves, and what row-level security holds every row to. Roles are held at its level. [Tenancy](./20-data-model.md#tenancy)
- **profile** — one kind of review quorum runs on a change, named by an id such as `security` or `code-review`, with lenses of its own. A result lists the profiles it ran, and each finding belongs to one. [What changes by profile](../20-using/10-the-queue-and-triage.md#what-changes-by-profile)
- **project** — what a repository's results are kept under: its runs, its findings and their decisions. An admin adds one. [Your first upload](../10-getting-started/30-your-first-upload.md)
- **provenance** — how a result reached the platform. In this version it is `upload`, and the run names the person who uploaded it. [The run view](../20-using/20-runs-and-history.md#the-run-view)
- **public view** — the form of a result that holds no reasoning and no research, and may withhold the discarded findings. A run says whether it is a full result or a public view. [The run view](../20-using/20-runs-and-history.md#the-run-view)
- **roles** — `viewer`, `triager` and `admin`, each holding what the one before it does: a viewer reads, a triager also uploads and decides, an admin also adds a project and gives roles. A person holds one, at the organization's level. [The three roles](../20-using/30-roles-and-members.md#the-three-roles)
- **run** — one result as the project received it: numbered in the order the project received its results, with its exact bytes kept beside what was read from them. [The run view](../20-using/20-runs-and-history.md#the-run-view)
- **session** — what the platform keeps of a person who signed in: a row in the database, which the browser's one cookie names. It ends when idle, at its absolute end and when the provider no longer stands behind it. [Sign-in and the policy](../30-security/30-sign-in.md#how-long-a-session-lives)
- **sort** — the order of the queue's rows: `Level, then latest seen` by default, `Oldest first`, `Newest first` or `Path`, which the address' `sort`, the `Sort` control and the `Level` and `Seen` headers agree on. [The sorts](../20-using/10-the-queue-and-triage.md#the-sorts)
- **step-up** — a second proof asked of an admin at an action. This version asks none. [What the platform bounds](../30-security/10-the-boundary.md#what-it-does-not-bound)
- **stored unread** — what a result of a release the platform does not hold is, when it is not refused as older than every release held: kept with its exact bytes, answered 202, then read or refused once the platform holds that release, which it never does for a pre-release or a build. [What the platform does with a version](./30-quorum-releases.md#what-the-platform-does-with-a-version)
- **triager** — the role that holds a viewer's permissions, and uploads a result and decides a finding. [The three roles](../20-using/30-roles-and-members.md#the-three-roles)
- **unreviewed** — a verdict that reached no level, but would reach an enabled level if its failed votes were counted as keeps: the outcome was never decided, so it is neither kept nor cleared. The queue never hides it by default. [The queue](../20-using/10-the-queue-and-triage.md#the-queue)
- **verdict** — one entry of a result's three lists, kept, discarded and unreviewed: quorum's account of one finding of one review. [A verdict becomes an occurrence](../20-using/20-runs-and-history.md#a-verdict-becomes-an-occurrence)
- **viewer** — the role that reads the projects, their runs and their findings. [The three roles](../20-using/30-roles-and-members.md#the-three-roles)
- **vote** — one lens's answer on a finding: it keeps it, rejects it, or gives no answer, which is a failed vote. [The queue](../20-using/10-the-queue-and-triage.md#the-queue)

## Acronyms

- **BFF** — backend-for-frontend: the platform is the identity provider's client and the browser is not, so every token stays on the server. [Signing in](../30-security/30-sign-in.md#signing-in)
- **CSP** — content security policy: the header that tells a browser what a page may load and run. [The policy](../30-security/30-sign-in.md#the-policy)
- **OIDC** — OpenID Connect: the protocol the platform signs people in through, with an identity provider such as Keycloak. [Signing in](../30-security/30-sign-in.md#signing-in)
- **PKCE** — proof key for code exchange: the check, `S256` here, that binds an authorization code to the sign-in that asked for it. [Signing in](../30-security/30-sign-in.md#signing-in)
- **RLS** — row-level security: PostgreSQL's rule that a query reads and writes only the rows a policy allows, which holds every row to one organization. [Tenancy](./20-data-model.md#tenancy)
- **TLS** — transport layer security: the encryption of a hop, to the pod and to the database. [The two ports, and TLS to the pod](../20-using/40-configuration.md#the-two-ports-and-tls-to-the-pod)
