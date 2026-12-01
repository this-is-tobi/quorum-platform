# Sign-in and the policy

This page is about what stands between a person's browser and the platform. For now it holds the part that is true from the first page the platform serves: the content security policy the web app runs under.

## The policy

The web app's shell, the page every path of the platform shows that is not the API's, the sign-in's or an asset, carries this policy, with a nonce of its own in two places:

```text
Content-Security-Policy: default-src 'none'; script-src 'nonce-<N>' 'strict-dynamic'; style-src 'self' 'nonce-<N>'; img-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; require-trusted-types-for 'script'; trusted-types vue; report-uri /v1/csp-reports; report-to csp
Reporting-Endpoints: csp="/v1/csp-reports"
```

Everything is refused unless a directive allows it. The app's code runs because its script tags carry the nonce; a script that the app's code then loads is trusted by `strict-dynamic`, and nothing else is, so a script an attacker manages to put in a page has no nonce and does not run. The app makes requests to its own origin and draws nothing from any other: no image, no font, no frame, no request to a third party. It loads no font at all, since it uses the system's.

**Every other response carries a policy too**, the API's, the sign-in's and every error's: `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`. A response that is data has nothing to run, so nothing is allowed.

## The nonce

A nonce is a value the policy and the page's own tags share, and an attacker cannot guess. **Each response of the shell holds a fresh one**: 16 bytes from the system's source of randomness, written in base64 without padding, which is 22 characters.

The web app is built with the word `QP_CSP_NONCE` where a nonce goes: Vite writes it into every script, style and preload tag of the shell, and into a meta tag its runtime reads for the tags it adds later. At start the platform splits the built shell on that word once, and each response joins the parts around its own nonce. A build whose shell holds no such word is refused when the platform starts, since under this policy it would be a blank page.

**The shell is never cached**, because its nonce is fresh for each response: `Cache-Control: no-store`. The files under `/assets/` have a hash in their names, so a response never changes and may be kept for good: `Cache-Control: public, max-age=31536000, immutable`.

Reka UI, the library of the app's dialogs, selects, tooltips and toasts, writes one `<style>` element when a select opens. The policy lets it run only with the nonce, so the app hands the nonce to the library once, from the meta tag. No template of the app has a `style` attribute: its styles are classes.

## Trusted Types

`require-trusted-types-for 'script'` makes the browser refuse to turn a string into code or markup through the places that do it, such as `innerHTML`: a value goes there only through a policy, and `trusted-types vue` names the one policy that may exist. Vue creates it for the static parts of its compiled templates, and the app's own code never calls one.

The app renders text as text. A lint rule makes `v-html` an error, so no string a model, a diff or a person wrote is ever read as markup.

**The browser suite checks it in Chromium, Firefox and WebKit.** It opens each primitive the app uses, the dialog, the selects, the tooltip and the toast, under the enforced policy, and every `securitypolicyviolation` event of the page is recorded: there are none. It then writes a string through `innerHTML` and sees the browser refuse it with a `TypeError`. A browser that does not enforce Trusted Types ignores those two directives, and the rest of the policy holds.

## What is reported

A browser that breaks a rule of the policy tells the platform, at `POST /v1/csp-reports`, in either of the two formats it sends: the older `report-uri`'s, `application/csp-report`, and the Reporting API's, `application/reports+json`. WebKit sends one report of the second shape under the first's media type, which the platform reads too.

- **Counted.** Each report adds one to `quorum_platform_csp_reports_total`, labelled with the directive it names. The label comes from the list of CSP's directives and from nothing else: a name the sender made up counts as `other`, so a stranger cannot grow the metric's labels. With no report, the metric is not in `/metrics` at all.
- **Logged, a little.** One line per report, with the directive and the scheme and host of what was blocked, such as `https://example.com`. Never a path, a query, the page's address or the sample of code the browser attaches.
- **Capped and throttled.** A body over 64 KiB is refused with 413 `request.too-large`. The whole platform takes ten requests a second, each counting at most 20 reports, and the eleventh request of a second is 429 `request.throttled` with `Retry-After: 1`, so the route that anyone can call cannot be used to fill a log.

The route is public and takes no header from the page: the browser sends a report itself, from whichever page broke the policy, so it is one of the two paths that the rule of [the API](../95-reference/10-api.md#what-every-request-goes-through) exempts from the custom header.

## Report-only until the release

`QUORUM_PLATFORM_CSP_REPORT_ONLY` is `true` by default. The platform then sends the same policy under `Content-Security-Policy-Report-Only`: a browser reports what it would have refused, and refuses nothing, so a page the policy would break is a line in the metric and not a blank screen. The shell keeps one directive enforced, `frame-ancestors 'none'`, which a report-only policy cannot hold and which no page of the app can break.

The release turns the default to `false`, after the app's suites have run with no report. The variable stays after that, for someone who has to debug a page the policy breaks: set it to `true`, read the reports, and set it back.

## Next

[How the platform is built](../95-reference/40-architecture.md)
