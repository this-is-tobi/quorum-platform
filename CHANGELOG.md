# Changelog

## [0.6.2](https://github.com/this-is-tobi/quorum-platform/compare/v0.6.1...v0.6.2) (2027-01-02)


### Bug Fixes

* keep the keyboard's place on a card that is loaded again ([0fdb3e1](https://github.com/this-is-tobi/quorum-platform/commit/0fdb3e1716ce413a9ff7dbcb3cc0a5a87d94a4d7))
* keep what was typed when someone else decided the finding first ([fe238e7](https://github.com/this-is-tobi/quorum-platform/commit/fe238e7f48caadfa8c1acbad074e39a4dc76f2c3))
* say a late upload's answer with its project, and select only the list that is shown ([22580af](https://github.com/this-is-tobi/quorum-platform/commit/22580af8588dce23565387900d3e9808e526fb04))
* say that a pre-release's result stays unread, not that an update will read it ([db599eb](https://github.com/this-is-tobi/quorum-platform/commit/db599ebdb954bec61239d5db7bcf347533758d2c))


### Performance Improvements

* read each finding of a run once when its suppressions are checked again ([5a7e437](https://github.com/this-is-tobi/quorum-platform/commit/5a7e437081502f19e0eb9c4f2ed05066d2eebb9b))
* write a run's findings in a few statements, not five for each ([ff5e9cf](https://github.com/this-is-tobi/quorum-platform/commit/ff5e9cfdd3b96b128699cec087bb94610406dcfb))


### Code Refactoring

* give each form the type its fields hold ([c791a93](https://github.com/this-is-tobi/quorum-platform/commit/c791a933fe27fdf1993ae997a2f1250e93158e31))


### Dependencies

* fetch the chart's dependency again when Chart.lock moves ([21fa52f](https://github.com/this-is-tobi/quorum-platform/commit/21fa52f90e1ae77bb08d43c1643ebebfd13ec160))
* run everything CI checks with one command ([a5e3bdd](https://github.com/this-is-tobi/quorum-platform/commit/a5e3bddf586cd2c87a9363c2aa43888aa5c680b4))

## [0.6.1](https://github.com/this-is-tobi/quorum-platform/compare/v0.6.0...v0.6.1) (2026-12-31)


### Bug Fixes

* underline the links under the half circle ([2fda343](https://github.com/this-is-tobi/quorum-platform/commit/2fda343c41acdfc35ce4cb91f655c7f4a08263c0))

## [0.6.0](https://github.com/this-is-tobi/quorum-platform/compare/v0.5.0...v0.6.0) (2026-12-30)


### Features

* count a project's open findings by folder, and list one folder's ([d08a999](https://github.com/this-is-tobi/quorum-platform/commit/d08a9994928ba7960fd14ad06e81f2f06856ff99))
* draw CI's trust as what is wired to a project, and the rule as a sentence ([5b04fd4](https://github.com/this-is-tobi/quorum-platform/commit/5b04fd4ceb0420810aab815848c0eb907aee531e))
* draw judgements, votes and runs as marks that differ by shape ([9684871](https://github.com/this-is-tobi/quorum-platform/commit/96848713902f3e0cc4f2e5e4557971ce28c2e489))
* give the app its own colours, type and shapes ([2e599de](https://github.com/this-is-tobi/quorum-platform/commit/2e599de5b9423ce956925aa1f651c6feb1ebe26e))
* give the sign-in pages, the dialogs and the empty states the same look ([54f932b](https://github.com/this-is-tobi/quorum-platform/commit/54f932b5c1a396029f345088b1b70a364a350a12))
* list the findings file by file, under a filter that reads as a sentence ([6c9aaae](https://github.com/this-is-tobi/quorum-platform/commit/6c9aaae874bedf0f36da2ccafd30a124746c46dd))
* make the projects the first page, with what waits in each ([5b72d2b](https://github.com/this-is-tobi/quorum-platform/commit/5b72d2bd252faa15e20cce20b13968996a5261d6))
* mark each run read whole, with gaps, stored or refused ([e224f26](https://github.com/this-is-tobi/quorum-platform/commit/e224f26af018b223c29528349c9b7d9773666753))
* order the findings of every project by project, then by file ([6cef538](https://github.com/this-is-tobi/quorum-platform/commit/6cef53879a54e1225d8111e9a17cad27c4e9bbbc))
* put the pages in a bar at the top, and a project's own beside its name ([b23929b](https://github.com/this-is-tobi/quorum-platform/commit/b23929b616c7a0096a0eee4f3dc13ceb5d08cc84))
* seat a project's findings in a half circle, one seat each while they fit ([4eafb14](https://github.com/this-is-tobi/quorum-platform/commit/4eafb14c86e9f17e78e346e7ab6d3035d5183575))
* show a finding's claim under its line, with the panel's votes wired to it ([1a93526](https://github.com/this-is-tobi/quorum-platform/commit/1a93526fcaa04bf174d0530dd8f6d1168fa4bee5))
* show a project's findings as a half circle, by folder and by profile ([3cbb86d](https://github.com/this-is-tobi/quorum-platform/commit/3cbb86de2632a38bd4fcac370a54eeccf7dfffeb))
* show who a team reaches, and the audit log as the chain it is ([4e40634](https://github.com/this-is-tobi/quorum-platform/commit/4e4063498cd0e2a92d1116f2981be0a4ecbcfc3f))
* wire the panel's votes to the code once a person has answered blind ([2a36e38](https://github.com/this-is-tobi/quorum-platform/commit/2a36e38da8203270e12028eb245802362ea2eb1d))


### Bug Fixes

* ask for the next findings of the list that is read, never of the one before ([cb35ccf](https://github.com/this-is-tobi/quorum-platform/commit/cb35ccfd9bb18e184f3bb86fdcbe78b8dc55c6eb))
* **deps:** export traces with OpenTelemetry 1.48.0, for CVE-2026-162188 ([4aa4a8e](https://github.com/this-is-tobi/quorum-platform/commit/4aa4a8ec2813778fbddbfbc60b20c80cd225373a))
* draw the projects with their figures, so that no row moves under the pointer ([3d31e40](https://github.com/this-is-tobi/quorum-platform/commit/3d31e40dcb0bd938f0dd01c473203289968f8f56))
* let the reader's font size grow every text ([d06ac20](https://github.com/this-is-tobi/quorum-platform/commit/d06ac203aee866272990ff3aa5f4916783562837))
* match the drawings where the pages differ from them, and clean what nothing uses ([fd882c6](https://github.com/this-is-tobi/quorum-platform/commit/fd882c619005d7e094cf175e4db0fe78f0d4b017))

## [0.5.0](https://github.com/this-is-tobi/quorum-platform/compare/v0.4.0...v0.5.0) (2026-12-23)


### Features

* add a hash-chained audit store ([af64930](https://github.com/this-is-tobi/quorum-platform/commit/af6493024c2706983d58a6b3cce36609c779fa39))
* add the Audit log page ([e6471f5](https://github.com/this-is-tobi/quorum-platform/commit/e6471f54419dcb8e1f562e27a5cfbb49d58de9d0))
* add the Blind labels page ([c6c204f](https://github.com/this-is-tobi/quorum-platform/commit/c6c204f058021e0b53dd6559e00289b61508b868))
* add the Teams page and a project's members ([ac208ce](https://github.com/this-is-tobi/quorum-platform/commit/ac208ce2b473f6217cfb4ec9c9d4acb0c0a58ef2))
* ask for a recent sign-in before a change of who can do what ([8047aa8](https://github.com/this-is-tobi/quorum-platform/commit/8047aa8e4b41109af07cf649207347a1d807d51b))
* check the audit chain each day and serve its entries ([1d38480](https://github.com/this-is-tobi/quorum-platform/commit/1d384803916eb3cc79bdcd71fdef024ef69266d2))
* confirm it is you before a change of who can do what ([4c0692e](https://github.com/this-is-tobi/quorum-platform/commit/4c0692e22a82c3ec0a41a1a475cb43b4adc8a449))
* count only the projects a person holds in every aggregate ([329205f](https://github.com/this-is-tobi/quorum-platform/commit/329205f25862dab828497320f7c334d713097aea))
* export a project's findings as SARIF ([9a7eb63](https://github.com/this-is-tobi/quorum-platform/commit/9a7eb63804cbd0acec44546b0f002c9007c0c27b))
* export a project's labels as cases for quorum bench ([7a061bb](https://github.com/this-is-tobi/quorum-platform/commit/7a061bbf025ae45163d90b282cea066a52dadaef))
* export findings from a project's page ([4d41d6c](https://github.com/this-is-tobi/quorum-platform/commit/4d41d6cea5378732e5146423c20a9b89c2b398c0))
* give a person or a team a role on one project ([832165f](https://github.com/this-is-tobi/quorum-platform/commit/832165ffc0bb3c0c1455fc52f4d817d674c3df99))
* narrow the projects, the queue and a batch to the projects a person holds ([a200f75](https://github.com/this-is-tobi/quorum-platform/commit/a200f75c58e85494d1e329ac85756fac9fc1c94e))
* read a person's role on a project from the organization, teams and the project ([52f0207](https://github.com/this-is-tobi/quorum-platform/commit/52f0207703d5bcbf0d028d57561147fb54854e33))
* read quorum 0.22.0's results ([5ec8caf](https://github.com/this-is-tobi/quorum-platform/commit/5ec8caf588ab3197c950484db3467e7fbd685b1f))
* record every act in the audit trail, in its own transaction ([a5dc05d](https://github.com/this-is-tobi/quorum-platform/commit/a5dc05d7bf56386699ebf4dc970c5e94747139aa))
* refuse chart values that loosen the pods, and test both replicas ([7a9405a](https://github.com/this-is-tobi/quorum-platform/commit/7a9405a0b19f0657ed2a2734476330de42b33641))
* serve findings to label with no word of the panel's verdict ([50116a4](https://github.com/this-is-tobi/quorum-platform/commit/50116a44eb0b5b80309025cf1cd2349f4b329d20))
* show a project's labels and how far two people agree ([48f709b](https://github.com/this-is-tobi/quorum-platform/commit/48f709b949cbb5cbcbc25006183b17d81eba82ae))
* show each project's controls by the role held on it ([dd595ad](https://github.com/this-is-tobi/quorum-platform/commit/dd595ad0cff13e3427a633ab6ad14aea047258a4))
* wait for the database at the start, and hold the log to naming nobody ([7fe8b78](https://github.com/this-is-tobi/quorum-platform/commit/7fe8b788db9917edebc54b7ad42a54154579f800))


### Bug Fixes

* answer the start of a device sign-in alike for every project ([abf3d49](https://github.com/this-is-tobi/quorum-platform/commit/abf3d49eafbef4a042a21011d480283904c834b6))
* begin a sign-in only when the person asks for one ([eb4383d](https://github.com/this-is-tobi/quorum-platform/commit/eb4383d18b991148526c21f0471c91c85a58f4ba))
* give the pod the memory its worst moment takes ([78eaeb6](https://github.com/this-is-tobi/quorum-platform/commit/78eaeb6b58e8f73ef6bec17d3e29be01208ad2bf))
* keep a panic of a background task from ending the platform ([230d156](https://github.com/this-is-tobi/quorum-platform/commit/230d1567ea03169596191e18bded0a59fee4eef0))
* keep the queue in place when the list of projects arrives ([a613933](https://github.com/this-is-tobi/quorum-platform/commit/a61393324aab31b39a47d3ed6239bd9c9d2368d7))
* leave Go room under the container's memory limit ([7f404ef](https://github.com/this-is-tobi/quorum-platform/commit/7f404ef3f6c858a29e6e68850f182ab7d83579c0))
* name the project on the runs page as the other pages do ([951eae8](https://github.com/this-is-tobi/quorum-platform/commit/951eae86d9c7f4b1a2033de602db605d1e2026a6))


### Performance Improvements

* read the step-up dialog's code when an act first needs it ([c30e4a4](https://github.com/this-is-tobi/quorum-platform/commit/c30e4a43ce319160972ca25944d42f4a68676e60))


### Code Refactoring

* say what each route asks its permission of ([eb658bc](https://github.com/this-is-tobi/quorum-platform/commit/eb658bcd25ee1e7850ae3717c884351d5042b058))


### Dependencies

* run Vite with Bun, as the image does ([05ea660](https://github.com/this-is-tobi/quorum-platform/commit/05ea6604fc16f5165ae36c87885f841f75e7ffbb))

## [0.4.0](https://github.com/this-is-tobi/quorum-platform/compare/v0.3.0...v0.4.0) (2026-12-23)


### Features

* read quorum 0.21.1's results ([6dbf9de](https://github.com/this-is-tobi/quorum-platform/commit/6dbf9de32ac4f10c9a3fc14a63d83da1c412ffbc))
* read the results of a later patch of a release held ([5e746be](https://github.com/this-is-tobi/quorum-platform/commit/5e746be54b54eae82b8c74b35a06b43c09678755))


### Bug Fixes

* drop the .git of a clone address when a project is added or changed ([b3c238d](https://github.com/this-is-tobi/quorum-platform/commit/b3c238db604134a2ec0bcc4fd47cd0c876fe1451))
* explain each reason for not exploitable, and each re-check ([09a5592](https://github.com/this-is-tobi/quorum-platform/commit/09a5592eb6ae27b241e13afa894a18a27c599229))
* say nothing of the quote beside the findings a proposal compares ([9796266](https://github.com/this-is-tobi/quorum-platform/commit/9796266ff7083d4fb80ff40858a94d7dfd1231ab))
* say the quoted code is in the evidence, not on the cited line ([d49876f](https://github.com/this-is-tobi/quorum-platform/commit/d49876feae4883db5ed0d09519dbd2f90738c449))

## [0.3.0](https://github.com/this-is-tobi/quorum-platform/compare/v0.2.0...v0.3.0) (2026-12-15)


### Features

* add a device sign-in that a person allows on the project's page ([5deeb34](https://github.com/this-is-tobi/quorum-platform/commit/5deeb34583eb329c6c97e6e4ab135ad49b043403))
* add a project's trust bindings, matched on CI's immutable claims ([648bcb4](https://github.com/this-is-tobi/quorum-platform/commit/648bcb40d637828b6f5c3df15b60d1830f4626ab))
* add quorum-runner, which submits a result from CI ([004f94b](https://github.com/this-is-tobi/quorum-platform/commit/004f94b2d23d8d7c3464c3e2d647da948a4ac680))
* add the CI issuers a platform trusts, and a limit per source ([a326521](https://github.com/this-is-tobi/quorum-platform/commit/a326521cadab293a51608ea5dc14773b9677bbe1))
* add the Results from CI settings, with a trust binding and the job to copy ([0be27b8](https://github.com/this-is-tobi/quorum-platform/commit/0be27b88e22565d197b75a05aceb1839de1c21c7))
* add the tables of CI's trust bindings and submit tokens ([71a6e23](https://github.com/this-is-tobi/quorum-platform/commit/71a6e23e2114177de424bee3bc4f1fcbfbf7dfd6))
* confirm or split a proposal, merging a finding's history and triage ([a96b90f](https://github.com/this-is-tobi/quorum-platform/commit/a96b90fe5c8b224d06ce8703395a3f1462a25c04))
* exchange a CI token for a ten-minute submit token ([739b104](https://github.com/this-is-tobi/quorum-platform/commit/739b104a46c9a7165ca7784b34890a24eace7cbb))
* let an admin set the organization's expiries ([6ee29c5](https://github.com/this-is-tobi/quorum-platform/commit/6ee29c569ff7ec31fbf8c30549c390ddd48dfb39))
* propose a new finding as possibly the same as one an edit moved ([f4e3911](https://github.com/this-is-tobi/quorum-platform/commit/f4e39115f144f0b0b8a3dea65d82379dc7b1ab01))
* read quorum 0.21.0's results ([3e796e6](https://github.com/this-is-tobi/quorum-platform/commit/3e796e605d80e34f90a274e8c50fffa3a9a0b0af))
* read the results of quorum 0.20.0, and bound meta.budgets at 256 entries ([69e4f37](https://github.com/this-is-tobi/quorum-platform/commit/69e4f3750dc6d72b2861b841c3d0afcbab955ce5))
* resolve a finding after N complete runs on the default branch, each absence logged ([2d1e888](https://github.com/this-is-tobi/quorum-platform/commit/2d1e88877c0a983e257769fe7a953fd030b27a98))
* show a CI run's claims, with links to its repository, commit and files ([ea497cc](https://github.com/this-is-tobi/quorum-platform/commit/ea497cc64611632162d4325781e16cbfa604c0bd))
* show a pull request's change on the project's dashboard ([a55f313](https://github.com/this-is-tobi/quorum-platform/commit/a55f31343bf98f45a60007196a1b832496e80de1))
* show proposals on the finding page and under Needs attention ([e1fdda1](https://github.com/this-is-tobi/quorum-platform/commit/e1fdda1848ad9d0ba2042cdf92eb632a480fe364))
* submit from a terminal by allowing its code on the project's page ([192e3a5](https://github.com/this-is-tobi/quorum-platform/commit/192e3a59a14d36c05789aeaa9bb47e3e706d5dcc))
* suppress a finding until its row or file changes, or a date ([dfd54fd](https://github.com/this-is-tobi/quorum-platform/commit/dfd54fd3f83ad6ed9250c17854e2c5924133334e))
* take a submit token on the upload, and record a CI run's claims ([7052bc0](https://github.com/this-is-tobi/quorum-platform/commit/7052bc07ae5a75e843cbdf1ce755d3d8dd0f24e1))
* verify a CI token against its issuer's keys, and sign one in tests ([6790dca](https://github.com/this-is-tobi/quorum-platform/commit/6790dca18d83f1d61760dd9bf9a98efdd8514843))


### Bug Fixes

* **deps:** build with Go 1.27.5 and golang.org/x/net 0.65.0, for GO-2026-7052 ([3380cc1](https://github.com/this-is-tobi/quorum-platform/commit/3380cc1566300d2814de6a4cf384da79a935827e))
* give the CI card's job id-token: write alone, and warn of self-hosted runners ([bd0abe4](https://github.com/this-is-tobi/quorum-platform/commit/bd0abe4e0016ef566eb95f20593eb0ede3ef4cd7))
* load the queue's reason dialogs on first ask, keeping its page in budget ([52b18e5](https://github.com/this-is-tobi/quorum-platform/commit/52b18e5995097d8b7cf3a63793133dbb0a57edca))

## [0.2.0](https://github.com/this-is-tobi/quorum-platform/compare/v0.1.0...v0.2.0) (2026-12-10)


### Features

* draw charts as SVG from the app's own templates, each with its table ([e44da10](https://github.com/this-is-tobi/quorum-platform/commit/e44da10c3b234ebc679d88e29fb3bc94cd4f0e28))
* edit, archive and restore projects, and refuse new results for an archived one ([0251edb](https://github.com/this-is-tobi/quorum-platform/commit/0251edb979dad7a91b3a0fc01aa101854be62486))
* frame every page in the sidebar, the switcher and the person's menu ([fa0da23](https://github.com/this-is-tobi/quorum-platform/commit/fa0da23200be23d75d51626dd205fbda886c8fe2))
* give every page its address, keep 0.1.0's working, and load each page alone ([8c841b4](https://github.com/this-is-tobi/quorum-platform/commit/8c841b450d8b059cc03f2f85872d2ecf34f4e7f6))
* guide the first run, and restyle upload, sign-in and the no-role page ([267b471](https://github.com/this-is-tobi/quorum-platform/commit/267b4714d8092940c92c792e1155aecf68c75fb2))
* list, add, edit, archive and restore projects in the app ([1b51dae](https://github.com/this-is-tobi/quorum-platform/commit/1b51dae07bb8039263313a8935aec617ae6f954d))
* manage members and read the platform's choices under settings ([cfa1c69](https://github.com/this-is-tobi/quorum-platform/commit/cfa1c6971c6c3df7797df52366c7469165d83277))
* open on an overview of every project's findings, runs and judgements ([f36da60](https://github.com/this-is-tobi/quorum-platform/commit/f36da60a020c84903dfa23d7ed3058a6a54ae909))
* read the results of quorum 0.19.0 ([c0c4473](https://github.com/this-is-tobi/quorum-platform/commit/c0c44732ede5f28e83adece6b14dafcbf0e0ecc9))
* restyle the web app on the owner's kit, its tokens and its fonts ([6ae97c0](https://github.com/this-is-tobi/quorum-platform/commit/6ae97c0b30734f89cb98e116e0844cd446011830))
* serve the dashboards' aggregates from one view of each finding's state ([4903cbf](https://github.com/this-is-tobi/quorum-platform/commit/4903cbfb2d1724dda47315ffd2f050ac50cc2870))
* show each project's dashboard with its tiles, five graphs and what needs attention ([b353f4e](https://github.com/this-is-tobi/quorum-platform/commit/b353f4eef68e0d7098ebef91b428b3272f396286))
* show each run's time, tokens and coverage, and a run's page as cards ([7f42623](https://github.com/this-is-tobi/quorum-platform/commit/7f42623c496942a90d91f6999fa00223f57bbba7))
* sort the queue, list findings across projects, and decide a batch of findings ([492ce98](https://github.com/this-is-tobi/quorum-platform/commit/492ce986b9f923a9b326e2f1c6bbaf3f58f2ce18))
* triage a finding with buttons beside its evidence, and walk its list past the first page ([0b1c6d8](https://github.com/this-is-tobi/quorum-platform/commit/0b1c6d8405f622cade1b02f9443bfa88e576c298))
* triage the queue with filters, sorting, a data grid and batches, across projects too ([a22b6f4](https://github.com/this-is-tobi/quorum-platform/commit/a22b6f4f2071ebcbda607ae019897f46ab93e24f))


### Bug Fixes

* keep the keyboard's focus on a button while its request runs ([1ed4b0a](https://github.com/this-is-tobi/quorum-platform/commit/1ed4b0aa3bcb4230a652f8c70a583a8bedd0bcce))
* keep the project switcher's list to its projects, with its search and links beside it ([9e998d3](https://github.com/this-is-tobi/quorum-platform/commit/9e998d300a7c801d276ffb9f6d20f633ec3130a7))
* match the projects' pages to their mockups, and settle the upload's card and empty states ([47a9fc6](https://github.com/this-is-tobi/quorum-platform/commit/47a9fc6cc294c326ece01323e92d00988a4bfee1))
* match the queues, the reason dialogs and the pager to their mockups at every width ([7d411b3](https://github.com/this-is-tobi/quorum-platform/commit/7d411b3d38588a25f4fbff126429faae4363831e))
* say only what the attention card checks when nothing needs attention ([1ea3e05](https://github.com/this-is-tobi/quorum-platform/commit/1ea3e05a5afa9eee06b6da2f6333d56ccc407407))
* thin the graphs' labels to their room, and settle what the redesign's first reviews left ([db2c845](https://github.com/this-is-tobi/quorum-platform/commit/db2c845da48feb2003eb3847b3694c4684ed08db))


### Code Refactoring

* read each graph card's figures and state through useGraphCard ([1ecd61c](https://github.com/this-is-tobi/quorum-platform/commit/1ecd61cc44379c0711734c63c236d4d3c6cbbc2f))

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
