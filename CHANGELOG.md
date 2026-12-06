# Changelog

## 0.1.0 (2026-12-06)


### Features

* add a test OIDC provider with PKCE, rotation and hostile switches, for tests and CI only ([25f8a1b](https://github.com/this-is-tobi/quorum-platform/commit/25f8a1ba0bacfbe90fb44bafaa81af0801971303))
* draw a pushed run from its result, the project's summary and what the platform chose ([063eeae](https://github.com/this-is-tobi/quorum-platform/commit/063eeae3f813128be7cd3cda0838f6aaa8538ddb))
* draw the sign-in pages, the first run and the upload, every string through shownText ([ac0ef66](https://github.com/this-is-tobi/quorum-platform/commit/ac0ef66d70f2959f30c30fa18f7eb34aab8ba669))
* enforce the content security policy by default, and document the boundary of 0.1.0 ([3f3b0f3](https://github.com/this-is-tobi/quorum-platform/commit/3f3b0f3b0e23e908889180aa3896efd86f3f70fd))
* follow each finding across runs by its fingerprint, never reading absence as evidence ([81d2a39](https://github.com/this-is-tobi/quorum-platform/commit/81d2a39605bd4e352d59056ac8237cb743f9a2e1))
* give each route its permission and decide every access in one checked function ([12ce076](https://github.com/this-is-tobi/quorum-platform/commit/12ce0767c29876823c59c1aee30558af02b3cba4))
* keep every row under forced row-level security, read by a role that owns nothing ([7768cb0](https://github.com/this-is-tobi/quorum-platform/commit/7768cb0605ee29487f06be5ca1b8003491b8f58e))
* record triage as append-only decisions on two axes, each with its evidence and its author ([4d600aa](https://github.com/this-is-tobi/quorum-platform/commit/4d600aaeea10e2d47a29ae5127cb4be07924b6d7))
* run the platform on one machine with Compose, signed in with a one-time code ([ab1f1ed](https://github.com/this-is-tobi/quorum-platform/commit/ab1f1edcd4c3e93ef15474c8cf86454be7a1549d))
* serve the api role with validated configuration, probes, metrics and a route table ([95e280a](https://github.com/this-is-tobi/quorum-platform/commit/95e280afdbe5ab2b4af00ad189491c07a24d30a1))
* serve the embedded web app under a nonce policy with Trusted Types, checked in three browsers ([0e826b2](https://github.com/this-is-tobi/quorum-platform/commit/0e826b20ccece5630898d744951635e4825cf3e8))
* ship a signed multi-arch image and a hardened chart with CloudNativePG or an existing database ([37981ec](https://github.com/this-is-tobi/quorum-platform/commit/37981ec48e11293e70753c5acd400e02ec2c2078))
* sign people in through OIDC with a backend-for-frontend that keeps every token server-side ([37b5036](https://github.com/this-is-tobi/quorum-platform/commit/37b50366bc4fc5f057e647f530f642fc9fb628c9))
* sign the one local admin in with a one-time code when no identity provider is set ([94a683c](https://github.com/this-is-tobi/quorum-platform/commit/94a683ce9b61391e6b1d5803af297295d1951e28))
* take a quorum result by upload, checked against its release's vendored schema first ([0a422dc](https://github.com/this-is-tobi/quorum-platform/commit/0a422dc82dc103f630634d8eb3398c4d99c12870))
* triage findings by keyboard in a dense queue, with a finding page for every profile ([99d3275](https://github.com/this-is-tobi/quorum-platform/commit/99d3275197dd41343b7f3a3b6f780ea29b16fb7d))


### Bug Fixes

* count a request its client abandoned as 499, not as an internal error ([2576988](https://github.com/this-is-tobi/quorum-platform/commit/25769885ecff4c85b0660b8a3ed939a2d7143c48))
* drop late answers on the runs list and the related line, and three sentences that read wrong ([3fe3d30](https://github.com/this-is-tobi/quorum-platform/commit/3fe3d303354e0c690272734cbb8008caf1b3afba))
* give the frame's links the 24 pixels of height every target has ([394eb44](https://github.com/this-is-tobi/quorum-platform/commit/394eb44edd45890cf66dfb9135251b5db896d85a))


### Code Refactoring

* share one test harness across the packages and split the largest files ([9e067ac](https://github.com/this-is-tobi/quorum-platform/commit/9e067acc600c8909c71b3ec30c38236706c2b888))


### Dependencies

* read the web app's root from import.meta.dirname, which Vite's native loader keeps ([8fb1612](https://github.com/this-is-tobi/quorum-platform/commit/8fb161265af4655830ef59ef756e641c02044591))
