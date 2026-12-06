# Security policy

quorum-platform stores the results of code reviews and decides who may read them and triage them. A vulnerability here is not an ordinary bug. If you find one, please report it privately rather than opening a public issue.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the repository's **Security** tab, choose **Advisories**, then **Report a vulnerability**, or go straight to <https://github.com/this-is-tobi/quorum-platform/security/advisories/new>. Describe what you found and, if you have one, a reproduction. You should get an acknowledgement within a few days.

Please don't open a public GitHub issue for a security report until a fix is available.

## Supported versions

The project is pre-1.0 and under active development. Only the latest release is supported; there is no backport policy yet.

## Scope

In scope: the `quorum-platform` binary and its API, the sign-in and the sessions it keeps, the tenancy that separates one organization's rows from another's, how an uploaded result is checked before it is stored, and the container image and Helm chart this repository releases. The boundary page of the docs (`docs/30-security/10-the-boundary.md`) says what the platform claims to guarantee, and the limits it says it has, which the threat model beside it ties to tests: a report that a documented tradeoff behaves as documented isn't a vulnerability, but a gap between what is documented and what actually happens is.

Out of scope: quorum itself, the code-review CLI whose results the platform reads, which has its own repository, and the identity provider or the database a deployment points the platform at.
