# How the platform is built

The platform is one Go binary, `quorum-platform`, with its web app inside. This page is where the parts are, and what each one is not allowed to know.

## The binary

`quorum-platform serve` runs the `api` role, the one this release serves. `quorum-platform migrate` brings the database's schema to the build's, as the owner, before `serve` starts. `quorum-platform openapi` prints the API's document, and `quorum-platform version` says what it was built from. Its settings are environment variables, [checked before a port is bound](../20-using/40-configuration.md).

The repository builds a second command, `quorum-runner`, which a CI job runs: `quorum-runner submit` reads the job's CI token, exchanges it at the platform for a token that uploads to one project, uploads the result and prints what the platform made of it. It links the standard library alone and shares no package with the platform but `internal/inert`, which shows a line of text from outside as text. [Results from CI](../20-using/25-results-from-ci.md) says what it prints.

## Two ports

| Port | Default | What it serves |
| --- | --- | --- |
| The app's | `127.0.0.1:8080` | The API, the sign-in and the web app. The only port a route or a gateway reaches |
| The internal | `127.0.0.1:9090` | `/livez`, `/readyz` and `/metrics`, never routed |

A request to the app's port goes through the same steps whatever it asks: its id, the security headers, the trace, the metrics and the log line, the recovery of a panic, the check of the Host, the refusal of a path that is no text and the rule for requests that change something. The registry's mux then finds its route, and the route's permission is checked before its handler runs.

**Every route is in one registry**, a Huma operation or a plain handler alike, with the permission it needs. An atom is asked of the project the path names, or of the organization; a route that spans projects says it is held on any of them (`api.RegisterHeld`), and one that spans them and does not say so is the organization's, which refuses more people and never fewer. The mux is built from the registry and from nothing else, so a route that is not in it does not exist. The web app has three routes there, all public: `GET /{$}` and `GET /{path...}`, which answer the shell, and `GET /assets/{file...}`, which answers the assets. A path the API or the sign-in own is theirs, and the shell never answers for it: an unknown `/v1/` path is a 404, not a page.

## The web app, inside

The app is a Vue 3 app in TypeScript, in `web/`, built by Vite with Bun, styled with Tailwind on [the kit](#the-kit), its dialogs, tooltips and menus Reka UI's, vendored as components under `src/components/ui/`. Its pages are in `src/pages/`, its frame in `src/layouts/`, the state it keeps in `src/composables/`, and what is pure in `src/lib/`. **It is built into the binary**: Vite writes it to `internal/web/dist/app/`, and `//go:embed` takes that folder into `quorum-platform`. There is no web image, no web server beside the platform and no `config.js`: what the app needs to know before anyone signs in, it asks the platform's own origin, at `GET /v1/config`.

```bash
make web          # builds the app into internal/web/dist/app
make build        # builds the app, then the binary that embeds it
make web-lint     # Bun's linter on the ESLint configuration, vue-tsc and knip
make web-test     # the unit tests, on Bun's test runner
make e2e-web      # Playwright, in Chromium, Firefox and WebKit, against bin/quorum-platform; needs Docker
make e2e-web-parts   # the same suite in six parts side by side, for a machine of ten cores or more
make docs-screenshots   # writes the README's two screenshots from the suite's fixture, on purpose and never in CI; needs Docker
make check        # CI's tests and linters in one command; needs Docker, Helm, gh and the browsers (make web-browsers)
```

**`make check` is what runs before a push.** It runs the Go code's checks, the web app's, the chart's tests and lint and the check of the exports side by side, then the browser suite in its parts and the Compose stack, then the timing tests alone. It prints a line for each check with its time, then what the failed ones said, and keeps every log of a run in a directory of its own under `.tools/check/`, which its last line names (the ten runs before it are kept too). `make check CHECKS="web-lint web-test"` runs some by name. A leftover `.only` is refused, as CI refuses it. `make check` lints and tests the web app with `CI` set, and the browser suite's parts refuse one by themselves, so `make e2e-web-parts` does by hand too, while `make web-test` and `make e2e-web` by hand accept one: in the file that holds it, the unit tests' runner then runs only what is marked, and says nothing of the tests it left out. It leaves to CI the image builds and the kind test (`make e2e-kind`), the scans, and the checks of commit messages, workflows and the chart's README and schema.

**The unit tests run on Bun's own test runner.** The `--parallel=2` of the `test` script gives them two workers at most and every spec file a fresh global. `web/bunfig.toml` says the rest: happy-dom for a page, `test`, `expect` and `vi` from the `vitest` module that Bun provides itself, `web/build/vue-loader.ts` compiling a `.vue` file with the compiler Vite's plugin uses, and `web/test-init.ts` setting up each file. That setup also mends what would let a failure through: the tests run in the `Europe/Paris` zone, since a time written in the wrong zone reads right in UTC, which Bun would use (`TZ=… bun run test` tries another); what Bun's code or happy-dom's throws is an `Error`, as in a browser, which in a file's fresh global it would not be; and Bun's matchers pass some values that differ (dates, sets, maps, errors, functions, URL parameters, forms), so `web/test-equality.ts` has them refuse what Vitest's own comparison, from `@vitest/expect`, refuses. The `vitest` package stays a development dependency, for its types and because CI's job looks for its name, with `@vitest/expect` at its version. In `web/`, `bun run test <files>` runs some of them; `bun test` alone would share one global between files. An error thrown inside a component names its `.vue` file, at a line of the compiled code and not of the source.

The binary serves from a database, so the browser suite needs one: `make e2e-web` needs Docker and the test database, and the suite's configuration starts and migrates it before its servers (`make test-db-up test-db-migrate`: the throwaway PostgreSQL of `compose.test.yaml`, on `127.0.0.1` alone).

The container image builds the app in its own stage, with the Bun the repository pins, and the Go stage takes the result in. A binary built before `make web` serves the API and answers the app's shell with 503, `the web app is not in this build: run make web, then make build`.

The app's types are generated from the API's document, `make generate` writing `web/src/types/api.d.ts`, and `make generate-check` fails when the committed file differs; the web app's own job in CI fails on the same drift. The app talks to the API through one typed client, `web/src/lib/api.ts`, which adds the header the platform asks of a request that changes something and throws a refusal as the problem it is.

**Every line a person reads lives in `src/lib/words/`**, one module for each part of the app, each with a spec that holds the exact string. It is the seam a translation would replace with message lookups of the same names: a page and a component never write a sentence of their own.

**Every size a person reads is in `rem`**, the breakpoints too, so that the browser's own font size reaches all of them. What is only drawn keeps pixels: borders, outlines, corners, shadows, blurs and the inside of a chart's SVG, whose places are measured in them. `src/units.spec.ts` reads the sources and fails on any other size in pixels, but those of its list, each with its reason. The `cramped:` variant is a window narrower than 18rem, as a phone with text twice the size is. At 16 pixels of text that is under 288 pixels, narrower than the 320 pixels the pages are held to.

The policy the shell runs under, and how it is checked, is on [the sign-in's page](../30-security/30-sign-in.md).

## The kit

The app's buttons, dialogs, fields, tables, menus and the rest are shadcn-vue's `new-york-v4` components at **v2.9.0** (commit `39cb0b277f009e47de2dc62c4217755fb9a27eec`), copied by hand into `web/src/components/ui/<name>/`: the registry's command line is never run, since it writes a configuration file and fetches over the network, and a copy by hand keeps the build off the network and every change reviewable in a diff. There are 22 folders: `alert`, `alert-dialog`, `button`, `checkbox`, `dialog`, `dropdown-menu`, `empty`, `field`, `input`, `label`, `native-select`, `popover`, `radio-group`, `separator`, `skeleton`, `sonner`, `table`, `tabs`, `textarea`, `toggle`, `toggle-group` and `tooltip`. A folder is there because the app imports it: `src/kit.spec.ts` fails on one that nothing does. The registry's `chart`, `command`, `kbd`, `pagination`, `scroll-area`, `select` and `data-table` are not vendored.

Every file takes the same three changes: the registry's `cn` package becomes the app's own `~/lib/cn`, its `@/registry/new-york-v4/ui/<name>` imports become `~/components/ui/<name>`, and the app's lint fixes the style. Each folder's `index.ts` opens with one comment that says the version, the commit and the changes beyond those, so what is here can be compared with the registry's release:

| Component | What differs from the registry's |
| --- | --- |
| `alert` | The words of a destructive alert are `--destructive` at full strength, where the registry's 90% reads under 4.5:1 |
| `alert-dialog`, `dialog` | A dialog is a sheet (`--card`, rounded by 28 pixels, the edge of `--qp-sheet-edge`) of up to 620, its heading on the left in the titles' cut, over a page dimmed more in the dark (`#010409c0`) than in the light (`#1f232899`), with a 4-pixel backdrop blur, left out under `prefers-reduced-transparency: reduce`; the dialog's Close is a round 32-pixel target at the top right; the content is no taller than the window less 32 pixels and scrolls inside, and a control the keyboard focuses in it is scrolled into view, since the focus trap goes round without scrolling; a title breaks a word that has no room, a name a person gave, rather than make the dialog scroll sideways; a cramped window keeps less room at the dialog's sides; the Close stands level with the title, the lead is 15 pixels, and the buttons stand side by side, wrapping, and filling the width on a phone |
| `button` | A button that is no link and names no type is `type="button"`, so that inside a form it submits only when it says `type="submit"`; a `busy` prop and `aria-disabled` make it look disabled and ignore a press while it keeps the focus, which `disabled` drops to `body` in every engine; every variant is a pill with no shadow and no focus halo, `default` filled in the text colour, `outline` with a 1.5-pixel edge in it, `destructive` with its edge and words in `--destructive` and no red fill, under white text of which the dark themes read under 4.5:1, and `link` in the link's colour; there is no `secondary`; the default size is 44 pixels high, and `xl`, for the main buttons of the pages outside the app, one or two to a page, is at least 52 pixels and wraps its words; an outline button has no fill of `--input` in the dark themes; in a cramped window every size wraps its words and grows with them; a small button's words are in 600, the others' in 650 |
| `checkbox` | `Minus`, for the box that holds part of a selection; a 1.5-pixel edge, checked in the link's colour, with no shadow or focus halo |
| `dropdown-menu` | A menu is rounded by 18 pixels with a control's edge, its items by 11; a destructive item under the focus has the light themes' tint in the dark ones too, where the deeper tint leaves its words under 4.5:1; a menu is no wider than the room it has, as its sub-menu already is; an item is 15 pixels |
| `empty` | An empty state is a sheet (`qp-sheet`), where the registry draws a dashed box, its words centred and balanced under a title in a card heading's cut; one inside a card passes `border-0` |
| `field` | A field's label is 15 pixels and semibold |
| `input`, `native-select`, `textarea` | A 1.5-pixel edge on a sheet's fill, with no shadow or focus halo, and no fill of `--input` in the dark themes, where muted and coloured words on it read under 4.5:1; the select is a pill, with less room at its sides in a cramped window, and an input is 44 pixels high; each gives and takes a string, where the registry's two inputs may give a number and its select any value or a list, and an option's value is a string |
| `popover` | Rounded by 18 pixels with a control's edge, as a menu is, and no wider and no higher than the room it has, past which it scrolls; the `cn` import is the app's `~/lib/cn` |
| `radio-group` | A 1.5-pixel edge on a sheet's fill, checked in the link's colour, with no shadow, focus halo or fill of `--input` in the dark themes |
| `skeleton` | `motion-reduce:animate-none`; filled with the edges' colour, and with `GrayText` under forced colours, which would otherwise paint it away |
| `sonner` | A toast's edge is a control's, as a menu's is; it is 22.25rem wide, so that it grows with the reader's text, and no wider than the window less 3rem |
| `table` | The headings are 14 pixels in secondary text and the rows 15; the first column starts and the last one ends with its words, so that a row's rule is no wider than they are |
| `tabs` | Quiet pills with no track, the selected one told by its edge and weight on a sheet's fill, where the registry's fill of `--background` sinks below its track in the dark themes; under forced colours, which paint a transparent edge like any other, the selected one alone has an edge, in `Highlight` |
| `toggle`, `toggle-group` | Quiet pills with no shadow or focus halo, the pressed one told by its weight and edge instead of a fill, the small size 28 pixels high; an outlined group has no shadow; under forced colours the pressed one alone has an edge, in `Highlight` |

The other 3 are the registry's, unchanged.

**The tokens** are in `web/src/styles/tokens.css`: the roles of the kit (`--background`, `--card`, `--border`, `--primary`, `--ring` and the rest) and the platform's own (`--qp-link`, `--qp-selected`, `--qp-mark` for a cited line, `--qp-sheet-edge`, the judgements, the counts, a good run), written as hex, since a browser maps a colour outside sRGB its own way and the contrast table was computed on these values. There are four palettes, light and dark each with standard and with more contrast, written in full in every block that selects one: the four of a person's choices (`data-theme` and `data-contrast` on `<html>`), the three of the system's preferences while a choice is not made (`prefers-color-scheme` and `prefers-contrast`), and the two where one is chosen and the other left to the system. Each block sets `color-scheme`, so a native select or a scrollbar draws in the theme. `web/src/styles/main.css` maps them to Tailwind's colours, sets the radii of the shapes (a sheet 22 pixels, a text input 12) and the rows' height (`--qp-row`, 44 pixels, and 32 under the compact density), defines the three looks a page is made of (`qp-sheet` for a surface, `qp-title` and `qp-heading` for a page's title and a card's heading) and holds the reduced-motion rule. A sheet has an edge only in the palettes with more contrast, where page and sheet are one colour, and in forced colours. The focus outline (3 pixels, solid, in `--ring`) is written outside every CSS layer, so that no utility, such as the kit's `outline-none`, cancels it: it is the one cue every focusable element shares, and a test reads it in each palette. A test holds every value, the contrast of each pair the design names, and that every two judgements stay apart for a reader who does not see red or green.

**The display choices** are a person's, kept in the browser and nowhere else: `qp-theme` (`light` or `dark`), `qp-contrast` (`standard` or `more`) and `qp-density` (`compact`). A script at the head of `index.html` reads them before the first paint and sets the attributes, writing only the values it knows, so that a stored dark theme never flashes light; `usePreferences` applies what changes afterwards. The system's theme, a contrast not chosen and the comfortable density leave their attribute off.

**The fonts** are Archivo, one variable file that covers weights and widths, and Atkinson Hyperlegible Mono for code, the latin subset of each, from `@fontsource-variable` 6.0, under the SIL Open Font License, whose texts are `web/public/fonts/LICENSE-archivo.txt` and `LICENSE-atkinson-hyperlegible-mono.txt`. The two files are bundled and served from the app's own origin under `font-src 'self'`, and Archivo is preloaded. **The icons** are `@lucide/vue`'s, imported one by one, and drawn as components, never as strings. **The marks** of a judgement, a vote and a run are the app's own SVGs, in `web/src/components/marks`, told apart by their shapes and hidden from a screen reader, their words beside them; each carries the class `qp-glyph`, by which the browser suite tells the app's own drawings from one a result's text could make. **The toasts** are `vue-sonner`'s, from its module build alone, drawn by one `Toaster` at the bottom right of the page; `useToast` says a sentence into it.

## The routes

The shell answers every path that is not the API's, the sign-in's or an asset, so the app's router, in `web/src/router.ts`, decides what a path shows. Every page is its own chunk, loaded the first time its address is opened, and every route says its layout and its crumbs, which make the document's title.

The layout is the frame a page stands in: the app's, or the bare one of the pages before a role. The app's frame is a skip link, a bar at the top, and the page under it in one column with the bar. The bar (`web/src/components/TopBar.vue`) holds the platform's name, on a project's pages the project switcher, the pages of where the person is (`pagesAt`, in `web/src/lib/nav.ts`) and the person's menu; it scrolls away with the page.

| Path | Name | Page |
| --- | --- | --- |
| `/` | `projects` | The first page: the projects, active and archived, with what waits in each, what else needs a person and how the judging goes; or the first run's page while no project exists |
| `/projects/:project` | `dashboard` | A project's dashboard |
| `/findings` | `findings` | The queue across projects: the findings of every active project, each row naming its project |
| `/projects/:project/findings` | `queue` | A project's queue |
| `/projects/:project/findings/:finding` | `finding` | A finding, by its number |
| `/projects/:project/labels` | `blind-labels` | The claims of a project a person labels before they see the verdict, one at a time |
| `/projects/:project/runs` | `runs` | A project's runs |
| `/projects/:project/runs/:run` | `run` | A run, by its number |
| `/projects/:project/upload` | `upload` | The upload to a project |
| `/projects/:project/device` | `device` | Where a person allows the code a terminal shows, in two steps: the code, then what the terminal asks and `Allow` or `Deny` |
| `/projects/:project/settings` | `project-settings` | A project's details, which an admin edits; its archive and its restore |
| `/projects/:project/settings/members` | `project-members` | Who holds what on a project, and where each role comes from |
| `/upload` | `upload-chooser` | The upload with no project, whose `Project` field chooses |
| `/settings/members` | `members` | The members and their roles |
| `/settings/teams` | `teams` | The teams, which an admin makes |
| `/settings/teams/:team` | `team` | A team, by its slug: its people, and its role on each project |
| `/settings/platform` | `platform` | What the platform chose |
| `/settings/audit` | `audit-log` | The audit trail, which an admin of the organization reads |
| `/sign-in`, `/sign-in/local`, `/no-role` | `sign-in`, `sign-in-local`, `no-role` | The pages before a role, centred under a half circle of free seats, with no bar |
| Any other path | `not-found` | `Nothing is at this address`, with the path under it, inside the shell, with `Go to your projects` |

The sign-in pages are the only routes open to a person who is not signed in; the no-role page needs a session. The guard sends a person where their session says they belong: the sign-in page of the platform's mode when no one is signed in, the no-role page when they hold no role, and the projects page for a person with a role who opens any of the three. One case is left alone, the sign-in page that asks a person who is signed in to [confirm it is them](../30-security/30-sign-in.md#confirming-it-is-you).

**Earlier addresses** keep working, each sent to its new address with its query and its hash:

| Address | Goes to |
| --- | --- |
| `/projects` | `/` |
| `/projects/:project/summary` | `/projects/:project` |
| `/admin` | `/settings/members` |
| `/upload` | `/projects/<project>/upload` when the project last visited, which the browser keeps as `qp-project`, is one the person may read; else it stays, as the upload with no project |

A cold load has no list of projects yet, and a redirect is synchronous, so `/upload` is a route that waits for the list the shell loads once, then chooses. A list that did not load leaves the person on the upload with no project, which says so, and never guesses a project.

**A page whose code did not load** is not left blank. After a deploy, a tab left open still names the files the last build had, and the browser cannot import them: the router's error handler then loads the address afresh, once, with `location.assign`, and notes the address in the tab's `sessionStorage` (`qp-page-retry`). If the same address fails again in that tab, or the tab cannot keep the note, the shell says `This page did not load. Reload to try again.` with a `Reload` button in the page's place, so that nothing loops. A page that loads clears the note. Any other error the router meets is reported as it would be without the handler.

## The web app's weight

Every `vite build` weighs the bundle against a budget, with a plugin in `web/build/checks.ts`: sizes are gzip at level 9, a KB is 1,024 bytes, and the fonts are weighed raw. The build runs with Bun wherever it is started, as in the image: Bun's gzip and Node's differ by about a KB on the shell.

| Part | What it sums | Budget |
| --- | --- | --- |
| Shell | The entry chunk and every chunk in the closure of its static imports | 140 KB |
| A page | Each dynamic entry under `src/pages/`, with the chunks it imports statically that are neither in the shell nor the charts | 40 KB each |
| Charts | The chunk named `charts`, with the chunks only it imports | 30 KB |
| CSS | Every `.css` file | 30 KB |
| Fonts | The `.woff2` files, raw | 2 files, 140 KB |

Each build prints one line, which names the largest page, and reads like this:

```text
budget: shell 139.5 of 140 KB · largest page QueuePage 37.9 of 40 KB · charts 13.0 of 30 KB · css 20.9 of 30 KB · fonts 2 files, 117.2 of 140 KB
```

The build fails, with every overrun listed, when a part is past its budget. It counts the font files exactly, two, and fails when a font preload of `index.html` names a file the build did not emit.

## The charts

The dashboards' charts are drawn by the app's own templates: SVG and HTML elements written in Vue components under `web/src/components/`, over `d3-array` for the two things arithmetic does badly, a nice maximum and its ticks. Nothing else of d3 is used. In the SVG ones, positions along x are percentages of the plot's width and along y are pixels, so nothing measures the page to place a mark, and a line is a `<line>` between two neighbouring points. The one thing measured is the plot's width, by a resize observer, to thin the labels of an axis: each label takes the widest label's estimated width and a gap, every n-th label is drawn so that none touches its neighbour, and the first and the last are kept where they fit, at any width and not at a breakpoint's. The chunk the build names `charts` holds the generic chart layer (the card, the legend, the table, the tooltip, the scales and the marks), `d3-array` and `internmap`; the graphs under `components/charts/graphs/` go with the pages that import them, so only a page that draws a chart loads them.

Each chart has the same parts: a card with its title, its legend, a sentence for a reader of the plot, its caption, and a switch between the chart and its table. The table is a real `<table>` with every value as text and every count a link to the findings it counts, and it is the keyboard path: the plot is a figure (`role="figure"`, named by the title and described by that sentence) whose drawn marks are links that no key reaches, so a page of charts does not put dozens of stops between its controls. The links a chart writes in words, a profile's name and what waits of it on a project's dashboard and the counts of the undecided findings by age, are reached with Tab, and each is named with what it counts. A pointer's tooltip is text only, stays while the pointer is over its mark or over it, and goes with Escape. Every text a chart draws, a profile's id included, goes through the shown text, as every other text a result or a person wrote does.

A colour is a class that reads one of the theme's data tokens, never a value a page passes, so the four palettes (light, dark, and each with more contrast) reach every mark from one stylesheet, `web/src/styles/charts.css`. The judgements differ by their shape as well as their colour: undecided is a fill with an edge, true a solid, not exploitable dotted and false struck. Under forced colours the page's own colours are dropped, so what colour alone would tell apart is told by texture: the pieces of a bar by judgement, by patterns of the system's colours (45 degrees for true, minus 45 for false, both for not exploitable), and the files a run reviewed in part, in the coverage graph, by one SVG pattern, which `ChartPatterns` draws once in the shell and which is striped as its legend's swatch is. Charts never animate.

The policy needs nothing of them. A chart is markup the template writes, not a string made into markup, so it needs no `innerHTML`; it has no `style` attribute, and the one object `:style` binding of the charts places the tooltip through the browser's style object; and it loads no image, font or data URL.

## What holds the policy

The shell runs under an enforced content security policy with Trusted Types, so a template that would break it must not reach a browser. Two things stop it, one where the code is written and one where it is built, and the browser suite is the last net.

**The lint** (`web/eslint.config.js`) makes these errors, each with a test in `web/src/lint.spec.ts` that fails when the rule is removed:

- a static `style` attribute (an object `:style` binding is allowed, since it is set through the browser's style object), `v-html`, a `<style>` or `<script>` drawn by a template, and a Reka `Primitive` rendered `as` one of them;
- `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `srcdoc` and `createContextualFragment` on any object, `DOMParser`, and a call to `createPolicy`, since the one Trusted Types policy is Vue's own, `vue`;
- an import of the `cn` package (the app's is `~/lib/cn`), of `lucide-vue-next` (the app's icons are `@lucide/vue`), of `vue-sonner`'s UMD build, which injects a `<style>` with no nonce, and of Reka's `SelectRoot`.

`make web-lint` checks them with `bun lint`, Bun's own linter, which reads that configuration; CI runs ESLint itself on it, and is the reference. `bun lint` leaves out ESLint's deprecated formatting rules (`max-len`, `indent`, `semi` and the like) and says nothing of it: none is on, and a case of `web/src/lint.spec.ts` fails when the configuration turns on any core rule that ESLint has deprecated.

**The build** (`web/build/checks.ts`, run by every `vite build`, so by every local build and by each CI job that builds the app) fails on a `style="` in an emitted script or in `index.html`, which is what Vue's static markup leaves of a template the lint could not see; on a `url(data:` in emitted CSS, which `img-src` and `font-src` refuse; on a script of `index.html` without `nonce="QP_CSP_NONCE"`; and on a number of font files other than two. `assetsInlineLimit` is 0, so Vite inlines no asset as a `data:` URL.

**The browser suite** installs a listener for `securitypolicyviolation` in every page, and fails a test whose page saw one. Its last spec of each browser reads the platform's count of reports and expects none. CI splits a browser's tests over jobs, and a job runs two parts side by side, each with a server and a database of its own and each ending with that spec. `web/e2e/part.sh` says which tests a part holds: a whole file goes to one, but the accessibility file's tests of the shared server go one at a time, so that the parts take about as long as each other. `make e2e-web-parts` runs the same parts side by side on one machine, and a test holds the list of the jobs to every part and every test to one of them.

## The packages

| Package | What it is | What it does not know |
| --- | --- | --- |
| `cmd/quorum-platform` | The command line | |
| `cmd/quorum-runner` | The command a CI job runs, `quorum-runner submit`, and its version | The platform: it links no package of it but `internal/runner` and, through it, `internal/inert` |
| `internal/runner` | The submission from a job: the CI's token, its exchange for a submit token, the upload streamed from the file, the retries, the exits and the lines it prints, from the platform's answers. It links the standard library and `internal/inert` | Anything of the platform's packages: it reads the platform's answers as JSON, and a test holds its copy of their shape to the platform's own |
| `internal/inert` | A line of text from outside shown as text: each hidden or control character becomes `<U+XXXX>`, and a line that would begin a workflow command of GitHub Actions is broken | Everything: it imports the standard library alone |
| `internal/config` | The settings, read and checked | The rest of the platform |
| `internal/server` | The two listeners, the middleware, the shutdown, and the steps that follow the read of a run, which it gives `internal/ingest` in the order they run | |
| `internal/routes` | The registry and its mux | |
| `internal/api` | The API's operations and its error model | |
| `internal/problem` | The one shape every refusal takes | Everything: it imports nothing of the platform |
| `internal/obs` | Logs, metrics and traces | A body, a cookie, a token |
| `internal/authn` | The sign-in: the OIDC client, the one-time code of the single-machine mode, the sessions, their cookie and their sealed tokens, how recent and of which strength a person's sign-in is, `GET /v1/me`, and the submit token a CI job presents as a bearer, which it finds by its hash and which is the principal of that request alone. The only package that reads the client's secret and the session key, and the only one that seals | What a role allows: it says who is asking, and the roles decide the rest |
| `internal/authz` | The roles, the permissions each holds, and the one function that decides every request of a route that needs one, from the role the person holds in the organization, or, for a submit token, from the one permission and project its scope names | How a person signed in: authn says who they are |
| `internal/admin` | What the platform chose and found: the lines of the platform page and of the start log, written once, and the route that answers them | How a choice was made: `internal/config` reads the settings, and this says what they came to |
| `internal/audit` | The audit trail: what an entry holds, its canonical JSON and its hash, the one function that adds an entry to the organization's chain, in the transaction of the act it is about, and the daily check of that chain | How an act is made: the package that makes it says what it was |
| `internal/auditlog` | The audit trail as an admin reads it: the route that lists its entries, with the names their ids have now. It is a package of its own because every package that records an act imports `internal/audit`, which therefore knows no route | How an entry is written or checked: `internal/audit` does both |
| `internal/members` | The admin's list of members, the setting of a role, and the first admin named at sign-in | What a role allows: authz decides |
| `internal/teams` | The roles below the organization's: the teams an admin makes and fills, and who holds which role on one project, a person or a team | What a role allows, and which of a person's counts: authz decides |
| `internal/archive` | What every writer answers for a project that is archived, and the read that tells one is | Who writes: it imports none of them, so that each can import it |
| `internal/projects` | The projects: the admin adds one, and every role that reads lists them and reads one | What a role allows: authz decides |
| `internal/ingest` | The upload of a result: the checks in their order, the run with its exact bytes and what is read of it in one transaction, the runs' routes, the reading of what was stored unread, and the hooks that follow a run's read: steps it is given, which run in the transaction that reads the run, for an upload and for a stored result read later alike, and end that transaction when one fails | What a release writes: `internal/contracts` says, and nothing of a result reaches a response or a log |
| `internal/identity` | Whether two findings are one: a finding's coarse key, which is its profile, file, category and function, and the proposals written when a run's read makes a finding that has the key of one the run did not find, as possibly the same as the one seen most recently, and the routes that list a finding's proposals and answer one: a confirm merges the new finding into the older in one transaction, and a split keeps the two for good. The proposals are the first of the hooks that follow a run's read | What a person decides: a proposal copies no decision, and nothing merges two findings until a person confirms |
| `internal/rules` | What the platform decides by itself after a run's read: a suppression whose re-check fired, whose row or whose file changed, is lifted by a decision of the rule's own, and a finding that complete runs on the default branch did not see, as many as the project's rule says, is resolved by one, with each absence in its evidence, and reopened by one when a later run finds it: written in the transaction of the read, which a person's decision at the same time beats | What a person decides: triage says, and a rule never changes a decision |
| `internal/triage` | The decisions: the three axes, the rules a decision keeps to, the chain of each axis and its conflict, the evidence a decision keeps, and the expiry of a not exploitable judgement or of a suppression | What a finding is: ingest reads it from its runs |
| `internal/findings` | The queue and the finding's page: the filter line and its one parser, the order, the counts and the cursor, and a finding's last occurrence with its decisions and its history | How a decision is made: triage says, and this reads |
| `internal/stats` | What the dashboards draw: the aggregates of a project's findings and runs, and of every project a person holds a role on, each response from one snapshot | How a finding came to be what it is: it reads the one view that says so |
| `internal/labels` | The blind labels: the next finding a person has to label, read by a query that names nothing of the verdict, and their answer, with the verdict in return | What a decision is: a label moves nothing of a finding |
| `internal/exports` | The files that leave the platform: a project's open findings as SARIF, and its labels as cases for `quorum bench`, each recorded in the audit trail before it is sent, and what each would hold | What a label is, or whether a decision holds: labels and triage say. Who decided what: no file does |
| `internal/contracts` | The quorum releases the platform reads: the schemas and the vectors vendored by release with their digests, checked at start, the cross-checks of the family, and the place of a refusal. The only package that reads the vendored files | The network and quorum's code: nothing is fetched while the server runs |
| `internal/citrust` | The check of the OpenID Connect token a CI job presents: the token's issuer must be one the settings name, its keys are the ones that issuer's discovery document points to, on the issuer's own host, and its signature (RS256 alone), audience, times and GitHub Actions' claims are held to what a trust binding is matched on. It answers with the claims, or the one fixed word that says why not, and a token whose issuer's keys cannot be had is refused. It is not go-oidc: that verifier gives `exp` no leeway and `iat` none, and fetches the keys again on every key ID it does not know, so a stream of tokens with made-up key IDs would make the platform fetch the issuer's keys once for each of them. Here the keys are fetched again at most once a minute, the callers that wait share the one fetch, and a document is read to 256 KiB and 64 keys at most, of RSA keys of 2048 to 4096 bits | Which project a token may submit to, the database and the sessions: it says what the token claims. No value of the token reaches an error or a log line: a refusal is one fixed word, and an issuer that cannot be reached is told by its configured address, an HTTP status or the network's error |
| `internal/trust` | What a project trusts of CI: its trust bindings, which name the repository by its id and its owner's, the repository's own workflow and the events that may submit, the four routes that write and read them, and the one function, `Match`, that holds a verified token to them. A binding is never matched on a repository's name, which can be renamed or taken over, and `pull_request_target` never matches whatever a row says | Whether a token is genuine: `internal/citrust` says what it claims, and this says whether the project trusts a token that does. What a role allows: authz decides |
| `internal/tokens` | The token service: the token of a CI job, or the sign-in of a terminal, exchanged once for one that uploads to one project for ten minutes | Whether a CI's token is genuine and what a project trusts: citrust and trust say |
| `internal/device` | The sign-in of a terminal that no browser reaches: the code it shows, and the person who allows it on the project's page | The token that comes of it, which is the token service's |
| `internal/web` | The web app's shell and assets, and the shell's policy | The database, and who is asking: the shell is the same for everyone |
| `internal/store` | The migrations, the typed queries and the one door to PostgreSQL: the only package that opens a transaction | Who is asking: it binds the deployment's organization, and the role above it decides the rest |
| `internal/dbtest` | A database of its own for each test, copied from a migrated template | Nothing outside the tests: no package's code but `internal/platformtest`'s imports it |
| `internal/oidctest` | The test OpenID Connect provider the sign-in's tests and CI sign in through. Given a request token it is also a CI forge: `GET /actions/token?audience=<audience>` with `Authorization: bearer <request token>` answers the ID token a GitHub Actions job gets, signed by the key set it serves, and `CIToken` writes a token with any claim changed, omitted or forged. Its command, `oidc-test-provider`, serves one `--issuer` a process, so a forge runs as a process of its own, as a Deployment named `ci-test-forge` in the kind test, with `--ci-request-token-file` (a file that holds the request token) and `--ci-claims-file` (a JSON file of the claims its tokens carry, under the field names of `oidctest.CIClaims`) | Nothing of a release: no image a release builds holds it |
| `internal/platformtest` | The platform as its packages' tests build it, in one place: the server on a database of its own, a person signed in with a role, a request sent as the page sends it, the log and the clock a test reads and moves | Nothing outside the tests: no package's code imports it, and no binary a release builds links it |
| `internal/repo` | The tests that read the repository itself: the docs, the workflows, the Dockerfile, the chart, Compose, the build tags and the layers of the last paragraph below. It holds no code but tests | Nothing outside the tests: it ships in no binary |

**A test holds these lines.** It reads what each package imports and names, as `go list` says, one row per rule: only `internal/store` imports the database's driver, only `internal/authn` seals and names the secrets' files, only `internal/contracts` reads the vendored contracts, `internal/web` depends on no database, no package's code imports `internal/dbtest` or `internal/platformtest`, the binary links no helper of the tests, and `internal/authn`, `internal/api`, `internal/problem` and `internal/routes` depend on neither `internal/authz` nor `internal/members`: the server hands the sign-in the two functions it asks of the roles.

[The threat model](../30-security/20-threat-model.md) says which tests hold each control, and [the glossary](./50-glossary.md) defines the words these pages use in one particular way.
