# The ASVS checklist

OWASP's Application Security Verification Standard is a list of what a web application should do to be secure, written so that each line can be checked. This page answers it for the platform, line by line, with the tests that hold each answer. It is for someone who has to decide whether to run the platform, and who asks the questions the standard asks.

It answers [version 5.0.0](https://github.com/OWASP/ASVS/releases/tag/v5.0.0), at levels 1 and 2 whole, and at level 3 for the five chapters that bear on what an admin does: authentication, sessions, authorization, OAuth, and logging. It is the platform's own reading of its own code, and nobody else has verified it. What it answers for is one deployment by the chart, with an identity provider; [the one-machine mode](./30-sign-in.md#the-one-machine-sign-in) is one person on their own machine, and is named where it differs.

The standard's text is not here: its licence is not this repository's. A row has the numbers of the requirements it answers, their level, and the platform's words, so read it beside the standard.

| Answer | Requirements |
| --- | --- |
| met | 162 |
| met by the deployment | 56 |
| not met | 30 |
| does not apply | 32 |

- **met**: the platform does it, and the row says how.
- **met by the deployment**: the platform leaves it to something it runs beside, the identity provider, the Gateway or the cluster. Whether yours does it is yours to check.
- **not met**: the platform does not do it, and the row says what holds instead.
- **does not apply**: the platform has no part the requirement is about.

A name in the last column is a Go test function or the title of a spec, and a test fails when one does not exist.

## V1 Encoding and sanitization

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 1.1.1 | 2 | met | A result is decoded once, and checked after it is. A path is decoded once, and one that is then no text is refused. | `TestTheChecksRefuseInTheirOrder`, `TestAPathThatIsNoTextIsNotFound` |
| 1.1.2 | 2 | met | Text is kept as it came and escaped where it is drawn: by Vue in a page, and by the writer of each exported file. | `TestTextIsInertInTheSARIF`, `TestPlainBreaksWhatAViewerLinksAndNothingElse` |
| 1.2.1, 1.2.3 | 1 | met | The app gives the page text and never markup, and every JSON body is written by an encoder. The one page the server writes holds nothing a person or a result wrote. | `makes no element, no dialog and no request off the platform's origin for an XSS corpus` |
| 1.2.2 | 1 | met | A link is built from parts that are each checked, on `https` alone, and a path is written a segment at a time. | `links a finding of a CI run to its file on the forge only as the file's own path, written a segment at a time`, `TestTheLinkNamesTheThreeThingsAnAddressIsBuiltFrom` |
| 1.2.4 | 1 | met | Every query is written in the tree and takes its values as parameters. | `TestNoTenantBoundReadsZeroRowsOfEveryTable` |
| 1.2.5 | 1 | met | The server starts no process. | |
| 1.2.6 to 1.2.8 | 2 | does not apply | There is no LDAP, no XPath and no LaTeX. | |
| 1.2.9 | 2 | met | No regular expression is built from what a caller sends: a search looks for the text itself. | |
| 1.3.1 | 1 | does not apply | Nobody writes HTML in the platform: there is no rich text editor. | |
| 1.3.2 | 1 | met | Nothing is evaluated on the server, and the policy forbids it in the browser. | `TestThePolicyIsExactlyDecision27s` |
| 1.3.3 | 2 | met | What goes in a header, a file's name or a workflow's command is made of the platform's own words, or is cut and freed of its hidden characters. | `TestLineHoldsNoHiddenCharacterWhateverItIsGiven`, `TestLineBreaksEachFormOfAWorkflowCommand` |
| 1.3.4 | 2 | does not apply | No SVG is taken from anybody: the app draws its own. | |
| 1.3.5 | 2 | met | Markdown, HTML and CSS in a result or a note are drawn as the characters they are. | `draws every vector input as quorum shows it, on the queue and the finding page` |
| 1.3.6 | 2 | met | The platform calls the addresses its configuration names and no other: a token that names another issuer causes no request, and an issuer's keys are read on its own host. | `TestATokenOfAnIssuerNotTrustedIsRefusedWithNoRequest`, `TestAnExchangeNeverReachesAnAddressTheTokenNames`, `TestAKeySetOnAnotherHostIsRefused` |
| 1.3.7 | 2 | met | The server has no template engine, and the app's templates are compiled when it is built. | |
| 1.3.8, 1.3.9, 1.3.11 | 2 | does not apply | There is no JNDI, no memcache and no mail. | |
| 1.3.10 | 2 | met | Every format string is a constant of the code, which `go vet` checks. | |
| 1.4.1, 1.4.3 | 2 | met | The server is Go, built without C and with no use of `unsafe`: the language checks every bound and frees the memory. | |
| 1.4.2 | 2 | met | A number is checked before it is made narrower, which the linter holds, and one a column cannot hold is kept at its largest. | `TestANumberAColumnCannotHoldIsKeptAtItsLargest`, `TestAPullRequestNumberPastInt32DoesNotFailTheSummary` |
| 1.5.1 | 1 | does not apply | No XML is read. | |
| 1.5.2 | 2 | met | What is read is JSON alone, into plain values. Its size, its depth and the number of its values are counted before it is decoded. | `TestHostileJSONIsRefusedBeforeItIsDecoded` |

## V2 Validation and business logic

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 2.1.1 | 1 | met | [The API](../95-reference/10-api.md) says what each route takes, and [the releases it reads](../95-reference/30-quorum-releases.md) what is checked of a result, in its order. | `TestTheOpenAPIDocumentIsWhatTheCodeDescribes` |
| 2.1.2, 2.1.3 | 2 | met | The same pages say the rules between fields, and each limit with whom it counts: a person, a source, a project, a server or the organization. | `TestTheProblemsTableHoldsEachTitleTheCodeSends` |
| 2.2.1 | 1 | met | A body is held to a schema that lists its fields, and one with a field more is refused. A result is held to the schema of the release that wrote it. | `TestUnknownFieldsAreRefusedOnTheDecisionsBodies`, `TestABodyOfAnotherShapeIsRefusedBySchema` |
| 2.2.2 | 1 | met | The server checks everything, whatever the app checked before it. | `TestTheMatrixOfRolesRoutesAndProjects` |
| 2.2.3 | 2 | met | What a schema cannot say of two fields is checked in code, for a result, a decision and a trust binding. | `TestEveryCrossCheckRefusesInItsWords`, `TestEachInvalidFieldHasItsProblem` |
| 2.3.1 | 1 | met | A sign-in, a device sign-in and an exchange each keep their state in the database, and a step serves once and in its turn. | `TestAStateIsUsedOnceAndExpiresAfterTenMinutes`, `TestADeviceCodeGivesOneTokenOnce` |
| 2.3.2 | 2 | met | Each limit the pages name is refused in the words they give it. | `TestABatchOfMoreThan100IsRefused`, `TestANinthBindingIsRefused`, `TestTheFifthUploadAtOnceIsRefusedBusy` |
| 2.3.3 | 2 | met | An act and its entry in the audit trail are one transaction: both are kept, or neither. | `TestAnActWhoseEntryFailsIsUndone`, `TestABatchRefusedForOneProjectRecordsNothing` |
| 2.3.4 | 2 | met | Two acts on one thing at once are put in order by a lock or a constraint of the database, and the second is told. | `TestTwoConfirmsAtOnceOneWins`, `TestTwoAdminsAtOnce`, `TestOfTwoAnswersAtOnceOneIsKept` |
| 2.4.1 | 2 | not met | What costs is bounded: four uploads and two exports at once, the sign-ins begun, the codes tried and the token service. The ordinary requests of a person who is signed in are not counted. | `TestTheTokenServiceIsLimitedPerSource`, `TestAThirdExportWaits`, `TestSignInsBeginAtMostTenASecond` |

## V3 Web frontend

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 3.2.1 | 1 | met | An answer of the API that a browser opens as a page runs nothing: its policy is `default-src 'none'`, its type is not guessed, and a result or an export is a download. | `TestEveryResponseCarriesTheSecurityHeaders`, `TestTheExactBytesAndTheirDigestAreKeptAndServedBack` |
| 3.2.2 | 1 | met | Text is set as text. The linter refuses every way of writing markup from a string. | `refuses innerHTML, outerHTML, insertAdjacentHTML, srcdoc and createContextualFragment` |
| 3.3.1 | 1 | met | Both cookies are `Secure` and begin with `__Host-Http-`. The one-machine mode, which has no TLS, has a plain one, on the loopback alone. | `TestSignInThroughTheProviderBeginsASessionWithTheHostHttpCookie`, `TestTheLocalCookieIsNeverSetOffALoopbackOrigin` |
| 3.3.2 to 3.3.4 | 2 | met | The session's cookie is `SameSite=Strict`, and the one that binds a sign-in to its browser is `Lax`, since the provider sends the browser back. No script reads either, and no body holds their values. | `leaves document.cookie empty for the page's scripts`, `TestNoSecretReachesALogAResponseOrAMetric` |
| 3.4.1 | 1 | not met | Every response asks for `https` for a year, which is what level 1 wants. It does not say `includeSubDomains`, which level 2 wants: the names under the platform's own are not the platform's to bind. | `TestAnHTTPSPublicURLAsksForHSTSAndALoopbackOneDoesNot` |
| 3.4.2 | 1 | met | No response has a CORS header, so no other origin reads one. | |
| 3.4.3 to 3.4.6 | 2 | met | The app runs under a policy with a fresh nonce for each response, which nothing may frame. Every response says `nosniff` and `no-referrer`. | `TestThePolicyIsExactlyDecision27s`, `TestTheShellCarriesAFreshNonceInEveryTagAndInThePolicy`, `TestEveryResponseCarriesTheSecurityHeaders` |
| 3.5.1, 3.5.2 | 1 | met | A request that changes something needs a header of the platform's own, which another site's page cannot send, and the browser's word that it is of the same origin. | `TestStateChangesNeedTheCustomHeaderAndASameOriginFetch`, `TestEveryRouteThatChangesSomethingNeedsTheCustomHeader` |
| 3.5.3 | 1 | met | No `GET` changes what the platform holds, but the two of a sign-in, which hold to the browser that began it and to a click. | `TestACallbackFromAnotherBrowserIsRefused`, `TestAnotherSiteCannotBeginASignIn` |
| 3.5.4 | 2 | met by the deployment | The platform answers on one host name of its own and refuses any other. Give it one that nothing else is served on. | `TestAWrongHostIsRefusedWith421` |
| 3.5.5 | 2 | does not apply | The app listens to no `postMessage`. | |
| 3.7.1 | 2 | met | The app is HTML, CSS and JavaScript, with no plugin. | |
| 3.7.2 | 2 | met | The one other host the browser is sent to is the identity provider the configuration names, and a sign-in returns to a path of the platform alone. | `TestAReturnPathOffTheOriginBecomesTheRoot`, `never has a sign-in return to another origin` |

## V4 API and web service

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 4.1.1 | 1 | met | Every body says its type, and a page its character set. | |
| 4.1.2 | 2 | met by the deployment | With a certificate the pod speaks TLS alone, and redirects nothing. Whether `http` is redirected, and for which paths, is the Gateway's to say. | `TestTheAppPortServesTLSFromTheThrowawayCA` |
| 4.1.3 | 2 | met | No header of a proxy is read: not the client's address, its scheme or its name. | `TestTheLimiterReadsNoForwardedHeader` |
| 4.2.1 | 2 | met by the deployment | Go's HTTP server lets `Transfer-Encoding` win over `Content-Length`, and refuses two lengths that differ. The Gateway in front of it reads each message first. | |
| 4.3.1, 4.3.2 | 2 | does not apply | There is no GraphQL. | |
| 4.4.1 | 1 | does not apply | There is no WebSocket. | |
| 4.4.2 to 4.4.4 | 2 | does not apply | There is no WebSocket. | |

## V5 File handling

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 5.1.1 | 2 | met | The one file taken is a result of quorum, in JSON. [The releases it reads](../95-reference/30-quorum-releases.md) says its size, what is checked of it, and what a refused one is answered. | |
| 5.2.1 | 1 | met | A result over the cap is refused before it is read, and four are read at once. | `TestTheChecksRefuseInTheirOrder`, `TestTheFifthUploadAtOnceIsRefusedBusy` |
| 5.2.2 | 1 | met | A file's name is not looked at. Its content is, whole, against the schema of the release it names. | `TestEveryFixtureIsValidAgainstItsVendoredSchema` |
| 5.2.3 | 2 | does not apply | No compressed file is taken. | |
| 5.3.1, 5.3.2 | 1 | met | A result is kept in the database, and no file is written nor read by a name anybody sends. | |
| 5.4.1, 5.4.2 | 2 | met | A file is served under a name the platform makes, such as `run-12.json`, and as a download. | `TestTheExactBytesAndTheirDigestAreKeptAndServedBack` |
| 5.4.3 | 2 | not met | No antivirus reads a result. It is JSON that passed a schema, or is marked unread, and is served as a JSON download to whoever may read the project. | |

## V6 Authentication

The platform takes no password: people sign in at the identity provider, and what this chapter asks of passwords and of second factors is the provider's to do.

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 6.1.1 | 1 | met | [Sign-in and the policy](./30-sign-in.md) says how many sign-ins begin at once and how many codes a person may try. Nobody's tries lock another person's account. A flood of sign-ins holds up the others that begin meanwhile, and nobody who is signed in. | `TestWrongCodesAreLimitedPerSession` |
| 6.1.2 | 2 | met by the deployment | The provider holds the words no password may contain. | |
| 6.1.3 | 2 | met | The same page describes each way in: the provider, the step-up, a terminal's sign-in and the one-machine code. [Results from CI](../20-using/25-results-from-ci.md) describes a job's. | |
| 6.2.1 to 6.2.8 | 1 | met by the deployment | Passwords are the provider's. | |
| 6.2.9 to 6.2.12 | 2 | met by the deployment | Passwords are the provider's. | |
| 6.3.1 | 1 | met by the deployment | Guessing a password is the provider's to stop. The codes that people type at the platform are counted. | `TestACodeExpiresAfterTenMinutesAndDiesAfterFiveWrongTries`, `TestWrongCodesAreLimitedPerSession` |
| 6.3.2 | 1 | met | No account comes with the platform: the first admin is the person the operator names, once. | `TestTheBootstrapAdminIsWrittenOnceWhileNoAdminExists` |
| 6.3.3 | 2 | met by the deployment | The provider asks for the second factor. `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` has the platform refuse a change of access whose sign-in had less. | `TestASignInBelowTheNamedStrengthDoesNotStepUp` |
| 6.3.4 | 2 | met | A route is registered with the permission it asks, or does not exist, and each mode answers its own sign-in alone. | `TestEveryRouteButThePublicOnesRefusesAnAnonymousRequest`, `TestTheLocalRoutesAre404WithAnIssuer`, `TestTheOIDCRoutesAre404InTheLocalMode` |
| 6.3.5 | 3 | not met | The platform tells nobody of an odd sign-in. The audit trail holds each sign-in with how it was made, and the log each refusal with its cause. | `TestASignInKeepsHowThePersonSignedIn` |
| 6.3.6 to 6.3.8 | 3 | met by the deployment | Factors, messages about them and the answers to a wrong password are the provider's. The platform sends no mail, and knows a person by the provider's subject. | |
| 6.4.1 | 1 | met | The platform gives out no password. The codes it makes are random, live ten minutes and serve once. | `TestEveryCodeIsTwelveCrockfordCharactersFromAllOfTheAlphabet`, `TestACodeSignsTheLocalAdminInOnce` |
| 6.4.2 | 1 | met by the deployment | Recovery is the provider's. | |
| 6.4.3, 6.4.4 | 2 | met by the deployment | Recovery is the provider's. | |
| 6.4.5, 6.4.6 | 3 | met by the deployment | Renewal and reset are the provider's. | |
| 6.5.1 | 2 | met | A code serves once, also when two use it at the same time. | `TestOneCodeSignsInOnceWhenManyUseItAtTheSameTime`, `TestACodeIsDecidedOnceByOnePerson` |
| 6.5.2 | 2 | not met | The two codes people type have 34 and 60 bits, and are kept as a plain SHA-256. A copy of the database gives the shorter one back to whoever tries them all within the ten minutes it lives, and it is still a person who is signed in that has to type it. | `TestADeviceCodeIsStoredAsItsHash`, `TestACodeIsKeptAsItsHashAndNothingElse` |
| 6.5.3 to 6.5.5 | 2 | met | Codes come from the system's source of randomness, hold more than 20 bits and live ten minutes. | `TestAUserCodeIsEightLettersOfTheBaseTwentyAlphabet`, `TestAnExpiredCodeCannotBeAllowed` |
| 6.5.6 to 6.5.8 | 3 | met by the deployment | Factors are the provider's. | |
| 6.6.1 | 2 | met by the deployment | The platform sends no message to a phone. | |
| 6.6.2, 6.6.3 | 2 | met | A terminal's code is of the one request that made it, and a person has five wrong tries in ten minutes on a server. | `TestADeviceSignInIsOfTheProjectItNamed`, `TestTheCheckAndTheDecisionShareTheCountOfWrongCodes` |
| 6.6.4 | 3 | met by the deployment | The platform sends no push. | |
| 6.7.1, 6.7.2 | 3 | met by the deployment | Keys and passkeys are the provider's. | |
| 6.8.1 | 2 | met | A person is the pair of an issuer and a subject, and a deployment signs people in with one issuer. | `TestASessionBegunUnderAPreviousIssuerEndsWhenTheIssuerChanges` |
| 6.8.2 | 2 | met | The signature of an ID token and of a CI token is always verified. | `TestAnIDTokenThatDoesNotVerifyIsRefused`, `TestAForeignSignatureIsRefused` |
| 6.8.3 | 2 | does not apply | There is no SAML. | |
| 6.8.4 | 2 | met | A change of access reads `auth_time`, and `acr` when the operator names a strength. A provider that says no time is taken as one that says the sign-in is old. | `TestTheStepUpRefusesAnOldOrMissingAuthTime`, `TestASignInBelowTheNamedStrengthDoesNotStepUp` |

## V7 Session management

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 7.1.1 to 7.1.3 | 2 | met | [How long a session lives](./30-sign-in.md#how-long-a-session-lives) says the two times, how they compare with NIST's, how many sessions a person may have, and what the provider's own session has to do with it. | |
| 7.2.1, 7.2.2 | 1 | met | The cookie names a session that the server keeps, and is checked there at each request. | `TestSignInThroughTheProviderBeginsASessionWithTheHostHttpCookie` |
| 7.2.3 | 1 | met | A session's id is 32 random bytes. | |
| 7.2.4 | 1 | met | Each sign-in makes a new session. A step-up ends the one it was asked from, and a person who is signed in begins no second one beside it. | `TestTheStepUpBeginsANewSessionAndEndsTheOld`, `TestASignInWithASessionOpenBeginsNoOther` |
| 7.3.1, 7.3.2 | 2 | met | A session ends after an hour without a request and after twelve hours, or the times the operator sets. | `TestTheSessionEndsWhenIdleAndAtItsAbsoluteEnd` |
| 7.4.1 | 1 | met | A session that ends is deleted. | `TestLogoutDeletesTheSessionAndNamesTheEndSessionURL`, `TestASignOutEndsTheSessionInWhateverStateItIs` |
| 7.4.2 | 1 | met by the deployment | A person disabled at the provider keeps their session until the access token it holds expires, when the provider refuses its refresh. A role that is taken away is gone at the next request. | `TestTheProvidersRefusalOfARefreshEndsTheSession`, `TestARoleOnAProjectTakenAwayEndsAtTheNextRequest` |
| 7.4.3 | 2 | met by the deployment | The provider offers it when a factor changes, and a session it ended ends here at the next refresh. | `TestTheProvidersRefusalOfARefreshEndsTheSession` |
| 7.4.4 | 2 | met | `Sign out` is in the menu of every page, and on the page of a person with no role. | `goes where the provider says on Sign out, and forgets who was signed in` |
| 7.4.5 | 2 | not met | An admin cannot end another person's session. They can take the person's roles away, which leaves the session nothing to read, and end it at the provider. | `TestARoleReadIsAsCurrentAsTheRequest` |
| 7.5.1 | 2 | met by the deployment | A person's mail, factors and recovery are changed at the provider. | |
| 7.5.2 | 2 | not met | A person sees none of their other sessions. Each ends by itself, an hour after its last request. | `TestTheSessionEndsWhenIdleAndAtItsAbsoluteEnd` |
| 7.5.3 | 3 | met | The ten acts that change who can do what need a sign-in from the last ten minutes. | `TestAnActOnAccessNeedsARecentSignIn`, `TestAChangeOfAccessWaitsForASignInOfTheStrengthTheChartNames` |
| 7.6.1 | 2 | met | A session never outlives its twelve hours, whatever the provider says, and ends when the provider refuses a refresh. Signing out ends both. | `TestTheProvidersRefusalOfARefreshEndsTheSession`, `TestLogoutDeletesTheSessionAndNamesTheEndSessionURL` |
| 7.6.2 | 2 | met | A sign-in begins with a click on the platform's own page: one that another site begins is shown that page. | `TestAnotherSiteCannotBeginASignIn` |

## V8 Authorization

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 8.1.1 | 1 | met | [Roles and members](../20-using/30-roles-and-members.md) and [Teams and projects](../20-using/32-teams-and-projects.md) say what each role may do, and where. | `TestTheTableNamesEveryRouteThatNeedsAnAtom` |
| 8.1.2 | 2 | met | The same pages say what an admin of one project sees of people, and [Blind labels](../20-using/34-blind-labels-and-exports.md#what-you-are-shown) what is held back from who labels. | |
| 8.1.3, 8.1.4 | 3 | met | Two things about a request matter beside the role, and the pages say both: how old and how strong the sign-in is, for a change of access, and the source's address, for the limits of the token service. | |
| 8.2.1, 8.2.2 | 1 | met | A route names its permission, on the organization or on the project its path names. A project a person has no role on is not found. | `TestTheMatrixOfRolesRoutesAndProjects`, `TestAPersonOfOneProjectLearnsNothingOfAnother` |
| 8.2.3 | 2 | met | A project's admin reads who holds a role there and not their other roles, and a verdict is held back until the label is given. | `TestAProjectsAdminReadsPeopleAndNotTheirOtherRoles`, `TestTheItemSaysNothingOfThePanel` |
| 8.2.4 | 3 | not met | No place, hour or device is looked at. A change of access asks for a recent sign-in, and the provider may look at the rest. | `TestAnActOnAccessNeedsARecentSignIn` |
| 8.3.1 | 1 | met | The server decides, and the app only hides what it would refuse. | `TestTheMatrixOfRolesRoutesAndProjects` |
| 8.3.2 | 3 | met | Roles are read at each request, a submit token's person and binding too. | `TestARoleReadIsAsCurrentAsTheRequest`, `TestADeviceTokenHoldsWhileTheRoleOnItsProjectDoes`, `TestATokenWhoseBindingWasReplacedOrDeletedIsRefused` |
| 8.3.3 | 3 | does not apply | There is one service, and it acts for nobody at another. | |
| 8.4.1 | 2 | met | Each query runs under row-level security that PostgreSQL forces, bound to one organization. | `TestEveryTableForcesRowLevelSecurityWithItsPolicy`, `TestAnotherTenantsRowsAreInvisibleAndUnwritable` |
| 8.4.2 | 3 | not met | An admin's pages need the role and the session, and a change of access a recent sign-in too. No state of the device is checked. | `TestAnActOnAccessNeedsARecentSignIn` |

## V9 Self-contained tokens

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 9.1.1 | 1 | met | A token's signature is verified before what it says is used. | `TestAPayloadChangedAfterItWasSignedIsRefused`, `TestAnIDTokenThatDoesNotVerifyIsRefused` |
| 9.1.2 | 1 | met | A CI token is `RS256` or refused. An ID token is of an algorithm the provider's discovery names, and never `none` nor one with a shared key. | `TestAnAlgorithmOtherThanRS256IsRefused` |
| 9.1.3 | 1 | met | Keys come from the issuers the configuration names. Whatever a token's own header points at is not read. | `TestAnExchangeNeverReachesAnAddressTheTokenNames`, `TestAKeySetOnAnotherHostIsRefused` |
| 9.2.1 | 1 | met | A token before its time or after it is refused, with a minute's leeway for a CI token. | `TestTheTimesHoldWithinAMinutesLeeway`, `TestAnIDTokenThatDoesNotVerifyIsRefused` |
| 9.2.2, 9.2.3 | 2 | met | An ID token signs in and does nothing else, a CI token is exchanged and does nothing else, and each must name the platform as its audience. | `TestAWrongAudienceIsRefused`, `TestABearerOnARouteThatTakesNoneIsRefused` |
| 9.2.4 | 2 | does not apply | The platform signs no token: its own are random, and mean something in its database alone. | `TestMintMakesAnOpaqueTokenAndTheHashTheDatabaseKeeps` |

## V10 OAuth and OIDC

The platform is a client of your identity provider, and a small authorization server of its own: it gives the submit token of a CI job and of a terminal. Where a row says the deployment, the authorization server is the provider.

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 10.1.1 | 2 | met | The provider's tokens stay on the server, sealed to their session. | `TestTokensAreSealedToTheirSession`, `TestNoSecretReachesALogAResponseOrAMetric` |
| 10.1.2, 10.2.1 | 2 | met | A callback serves once, in the browser that began the sign-in, with that sign-in's PKCE verifier and nonce. | `TestACallbackFromAnotherBrowserIsRefused`, `TestAStateIsUsedOnceAndExpiresAfterTenMinutes` |
| 10.2.2 | 2 | met | There is one provider, and a callback that names another issuer is refused. | `TestACallbackNamingAnotherIssuerIsRefused`, `TestAMissingIssParameterIsRefusedWhenTheProviderStatesIt` |
| 10.2.3 | 3 | met | Three scopes are asked for: `openid`, `profile` and `email`. | |
| 10.3.1 to 10.3.4 | 2 | met | The API takes the submit tokens it gave itself: each is for one project and one permission, and is of a person or of a binding. An act that needs a recent sign-in takes no token. | `TestACIScopeHoldsOnePermissionOnOneProject`, `TestASubmissionToAnotherProjectIsRefused`, `TestAddRefusesAStepUpOnARouteThatCannotAskForOne` |
| 10.3.5 | 3 | not met | Whoever holds a submit token can use it. It lives ten minutes, submits to one project and reads nothing. | `TestTheSubmitTokenIsStoredAsItsHashAndLivesTenMinutes` |
| 10.4.1 to 10.4.5 | 1 | met by the deployment | They are the provider's, and [the Keycloak client](../10-getting-started/20-deploy-on-kubernetes.md#the-keycloak-client) says what to set. The platform's own server has no redirect and gives no refresh token. | `TestTheTokenServiceTakesOnlyItsForm` |
| 10.4.6 | 2 | met by the deployment | The provider enforces PKCE. The platform refuses to start with one that does not say it does. | `TestAProviderWithoutS256IsRefusedAtStart` |
| 10.4.7 to 10.4.11 | 2 | met by the deployment | They are the provider's. The platform proves who it is with its client's secret, and its own server registers nobody. | |
| 10.4.12 | 3 | met by the deployment | It is the provider's. | |
| 10.4.13, 10.4.14, 10.4.16 | 3 | not met | The platform pushes no authorization request, binds no token to a key, and proves who it is with a secret and not a key of its own. The secret stays on the server, and PKCE and the nonce bind each sign-in. | `TestTheOIDCClientAndTheSecretsPrintNoSecret` |
| 10.4.15 | 3 | does not apply | No `authorization_details` is sent. | |
| 10.5.1 | 2 | met | The ID token must hold the nonce of its sign-in. | `TestAnIDTokenThatDoesNotVerifyIsRefused` |
| 10.5.2 | 2 | met | A person is their issuer and their subject, never their name or their address. | `TestASessionBegunUnderAPreviousIssuerEndsWhenTheIssuerChanges` |
| 10.5.3 | 2 | met | A discovery document that names another issuer stops the start. | `TestAProviderThatNamesAnotherIssuerIsRefusedAtStart` |
| 10.5.4 | 2 | met | The ID token must be for the platform's client. | `TestAnIDTokenThatDoesNotVerifyIsRefused` |
| 10.5.5 | 2 | does not apply | The platform takes no back-channel sign-out. | |
| 10.6.1, 10.6.2 | 2 | met by the deployment | They are the provider's. | |
| 10.7.1, 10.7.2 | 2 | met | A person allows each terminal by typing its code, on a page that says which program asks, for what, on which project, for how long and since when. | `TestTheCheckAnswersWhenTheTerminalBeganAndChangesNothing`, `TestACodeIsDecidedOnceByOnePerson` |
| 10.7.3 | 2 | not met | A person cannot list the terminals they allowed, nor take one back. What they allowed lasts ten minutes, and ends sooner when their role does. | `TestTheDeviceTokenLivesTenMinutesFromTheAllow`, `TestTheDeviceTokenHoldsOnlyWhileThePersonsRoleDoes` |

## V11 Cryptography

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 11.1.1, 11.1.2 | 2 | not met | There is no written policy for keys and no inventory of them. [The deploy page](../10-getting-started/20-deploy-on-kubernetes.md#the-two-secrets) says how the session's key and the client's secret are made and who reads them, and [Sign-in and the policy](./30-sign-in.md#a-new-session-key) what a new key does. | `TestANewSessionKeyEndsTheSessionsSealedUnderTheOld` |
| 11.2.1 | 2 | met | Cryptography is Go's standard library, and `go-jose` on top of it for tokens. | |
| 11.2.2 | 2 | not met | A key is replaced by a setting, and an algorithm by a release. What an old key sealed is not sealed again: those sessions end, and people sign in. | `TestANewSessionKeyEndsTheSessionsSealedUnderTheOld` |
| 11.2.3 | 2 | not met | What the platform seals and hashes has 128 bits or more. The keys of an issuer are the issuer's to choose, and the 2048 bits of RSA that GitHub signs with are taken. | `TestAKeySetOverItsBoundsIsRefused` |
| 11.3.1, 11.3.2 | 1 | met | The one cipher is AES-256 with GCM. The padding of PKCS #1 v1.5 is met in the signatures of issuers alone. | `TestTokensAreSealedToTheirSession` |
| 11.3.3 | 2 | met | What is sealed is bound to its session, and does not open when it is changed or moved. | `TestTokensAreSealedToTheirSession` |
| 11.4.1 | 1 | met | The one hash is SHA-256. | |
| 11.4.2, 11.4.4 | 2 | does not apply | No password is kept, and no key is made of one. | |
| 11.4.3 | 2 | met | The audit trail's chain and the digest of a result are SHA-256. | `TestTheHashOfTheVectors`, `TestTheExactBytesAndTheirDigestAreKeptAndServedBack` |
| 11.5.1 | 2 | not met | The ids of sessions, the tokens, the states and the nonces are 128 random bits or more. The two codes people type are random and shorter, 34 and 60 bits, so that they can be typed: they live ten minutes, and wrong tries are counted. | `TestAUserCodeIsEightLettersOfTheBaseTwentyAlphabet`, `TestWrongCodesAreLimitedPerSession` |
| 11.6.1 | 2 | met | The platform makes no pair of keys and signs nothing. It verifies signatures with the algorithms V9 names. | |

## V12 Secure communication

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 12.1.1 | 1 | met | TLS 1.2 is the least the platform speaks, as a server and as a client, and 1.3 is preferred. | `TestTheAppPortServesTLSAtTLS12AtLeast` |
| 12.1.2 | 2 | met | The suites are the ones Go chooses, which keep the weak ones out. | |
| 12.1.3 | 2 | does not apply | No client certificate is used to know who somebody is. | |
| 12.2.1, 12.2.2 | 1 | met by the deployment | People reach the Gateway, whose certificate and listeners are yours. The platform refuses a public URL that is not `https`, off the loopback. | `TestLoadRefusesAPublicURLThatIsNotHTTPSOffLoopback` |
| 12.3.1, 12.3.3 | 2 | not met | The database, the provider, the CI issuers and, with a certificate, the Gateway are reached or served over TLS. The internal port, with the probes and the metrics, is plain HTTP: it holds no secret and no text of a result, and is not on the Gateway's route. | `TestLivezAndReadyzAnswerOnTheInternalPortAlone`, `TestTheProbesUseTheInternalPort` |
| 12.3.2 | 2 | met | Every certificate is verified, and nothing turns that off for the provider or an issuer. For the database, the platform page says what the connection verifies. | `TestAnIssuerOfAPrivateCAIsReachedThroughTheCAFile`, `TestTheDatabaseLineSaysWhatTheConnectionIs` |
| 12.3.4 | 2 | met | The chart has the Gateway verify the pod's certificate by its authority and its name, and the pod the database's. | `TestTheHTTPRouteAndTheBackendTLSPolicyNameTheirTargets`, `TestThePlatformConnectsAsTheAppRoleOverVerifiedTLS` |

## V13 Configuration

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 13.1.1 | 2 | met | The platform talks to its database, to the provider, to the CI issuers and to a trace collector, each named by [a setting](../20-using/40-configuration.md#every-setting). Nobody who uses it can name another. | `TestEveryVariableTheConfigReadsIsDocumented` |
| 13.2.1 | 2 | not met | The platform is known to its database by a password and to the provider by its client's secret, neither of which changes by itself. Each is a file, of an account made for the platform, and goes over TLS. | `TestLoadReadsTheSecretFilesTrimmedAndRefusesWhatHoldsNone` |
| 13.2.2 | 2 | met | The role that serves owns no table and cannot step around the policies, and the pods hold no token of the cluster's API. | `TestTheAppRoleHoldsExactlyTheGrantsOfTheMatrix`, `TestServeRefusesAConnectionThatOwnsTheTables`, `TestTheChartRendersHardenedPods` |
| 13.2.3 | 2 | met | No credential has a default. | `TestLoadRequiresWhatAnIssuerNeeds` |
| 13.2.4 | 2 | met | The addresses the platform calls are the ones of its configuration. | `TestAnExchangeNeverReachesAnAddressTheTokenNames`, `TestARedirectFromTheIssuerIsNotFollowed` |
| 13.2.5 | 2 | met by the deployment | The chart has a network policy that lets out what it names and nothing more, `networkPolicy.enabled`, which is off until you name your peers. | `TestTheNetworkPolicyRefusesAPodOutsideItsPeers`, `TestThePlatformReachesTheCIIssuerOnlyThroughItsEgress` |
| 13.3.1 | 2 | met by the deployment | The platform reads each secret from a file and refuses one in its environment. What keeps the files, a vault or the cluster, is yours. | `TestLoadRefusesASecretInTheEnvironment` |
| 13.3.2 | 2 | met | Each container mounts the secrets it needs and no other. | `TestEachContainerMountsOnlyItsOwnSecretsAsFiles` |
| 13.4.1 | 1 | met | The image holds the program and nothing of the repository. | `TestTheLastStageOfTheDockerfileIsThePlatform` |
| 13.4.2 | 2 | met | The program has no debug mode and serves no profile of itself. An internal error says its number and no cause. | `TestAnInternalErrorNamesTheRequestAndNothingElse` |
| 13.4.3 | 2 | met | The app's files are served one by one, and a directory is not found. | `TestPathsUnderV1AuthAndAssetsNeverFallBackToTheShell` |
| 13.4.4 | 2 | met | No route takes `TRACE`. | `TestTheRoutersOwnRefusalsAreProblemsWithTheHeadersEveryResponseCarries` |
| 13.4.5 | 2 | met | The API's document is not served, and the metrics and the probes are on a port of their own. | `TestHumaServesNoDocsPageAndNoSchemaLinks`, `TestLivezAndReadyzAnswerOnTheInternalPortAlone` |

## V14 Data protection

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 14.1.1, 14.1.2, 14.2.4 | 2 | not met | Data is not sorted into levels. [What the platform bounds](./10-the-boundary.md) says what holds for each kind: results and decisions by organization and project, tokens by their session, people in the audit trail by an id. | `TestNoEntryHoldsATokenANoteOrAClaim` |
| 14.2.1 | 1 | not met | No session, key or typed code is ever in an address. The sign-in's protocol puts two things there: a code that serves once with a verifier the server keeps, and, at a sign-out, the ID token that tells the provider whose session to end. | `sends the code of a terminal in a request body and in no address, on the device page`, `TestTheRequestLineHoldsTheRoutePatternAndNoQuery` |
| 14.2.2 | 2 | met | Nothing is cached on the way: every answer but the app's own files says `no-store`. | `TestAssetsAreImmutableAndTheShellIsNotCached`, `TestTheAnswerIsNeverCached` |
| 14.2.3 | 2 | met | The app calls its own origin alone, and has no tracker. | `caused zero policy reports over the whole suite` |
| 14.3.1 | 1 | met | A session that ends takes its page off the screen, and a sign-out leaves the app for the provider. What the app held in memory goes with the page, at the sign-out or at the next sign-in. | `goes where the provider says on Sign out, and forgets who was signed in` |
| 14.3.2 | 2 | met | Every answer of the API says `no-store`. | `TestEveryResponseCarriesTheSecurityHeaders` |
| 14.3.3 | 2 | met | The browser keeps how the app looks, the short name of the last project opened, the address of a page whose code did not load, and, during a step-up, the page and the control to come back to. | |

## V15 Secure coding and architecture

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 15.1.1, 15.2.1 | 1 | not met | No page promises how soon a dependency with a vulnerability is replaced. A change does not merge while its image holds a known one, high or critical, that has a fix, and updates are proposed as they come out. | |
| 15.1.2 | 2 | met | Every dependency is pinned with its hash, and the image of a release has an SBOM, attested. | `TestEveryImageOfTheDockerfileIsPinnedByDigest`, `TestEveryUseIsTheCatalogAtV0OrPinnedByCommit` |
| 15.1.3, 15.2.2 | 2 | met | [What the platform holds](../10-getting-started/20-deploy-on-kubernetes.md#what-the-platform-holds) says what an upload and an export cost, how many run at once, and what the next one is answered. | `TestTheFifthUploadAtOnceIsRefusedBusy`, `TestAThirdExportWaits`, `TestAPlaceIsFreeAgainWhenTheClientReadsNothing` |
| 15.2.3 | 2 | met | The image is the program alone. What the tests need is built apart and never published. | `TestTheTestProviderImageIsBuiltAndNeverPushed` |
| 15.3.1 | 1 | met | Each answer has a type of its own that lists its fields, and the document of the API is made of them. | `TestTheOpenAPIDocumentIsWhatTheCodeDescribes` |
| 15.3.2 | 2 | met | No call to the provider or to an issuer follows a redirect. | `TestARedirectFromTheIssuerIsNotFollowed` |
| 15.3.3 | 2 | met | A body with a field its route does not list is refused. | `TestUnknownFieldsAreRefusedOnTheDecisionsBodies` |
| 15.3.4 | 2 | not met | Behind a Gateway every request comes from its address, and the platform reads no header that says another. So the limits by source hold everybody behind it together, and the log names no address. | `TestTheLimiterReadsNoForwardedHeader` |
| 15.3.5 | 2 | met | The server is Go and the app strict TypeScript: a value has one type, and is compared as it. | |
| 15.3.6 | 2 | met | A name that a result chose is looked up without the object's prototype. | `looks a word up as its own key, never through the prototype` |
| 15.3.7 | 2 | met | Each value is read from the one place its route names: the path, the query, a header or the body. | `TestTheTokenServiceTakesOnlyItsForm` |

## V16 Logging and errors

The platform keeps two records. The log says what the program did, names nobody, and goes to the standard output. [The audit trail](./40-the-audit-trail.md) says who did what, and is in the database.

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| 16.1.1 | 2 | met by the deployment | The pages say what the platform records and in what form. Where the log is kept, for how long and who reads it is yours to say. | `TestThePageListsEveryActionAndItsKeys` |
| 16.2.1 | 2 | not met | A line of the log says when, which route and how it ended, and never who. An act that is done has its person in the audit trail; one that is refused has no person anywhere. | `TestTheRequestLineHoldsTheRoutePatternAndNoQuery`, `TestNoPersonReachesTheLog`, `TestEveryOperationThatWritesLeavesItsEntry` |
| 16.2.2 | 2 | met | Every time has its offset, and the trail's are in UTC. The clocks are the nodes'. | `TestAnEntryIsHashedWithTheTimeTheDatabaseKeeps` |
| 16.2.3 | 2 | met | The log goes to the standard output, and traces to the one address the operator names, or nowhere. | `TestTracesAreExportedOnlyWhenAnEndpointIsSet` |
| 16.2.4 | 2 | met | A line of the log is a JSON object, unless the operator asks for text. | `TestLoggerFollowsTheConfiguredFormatAndLevel` |
| 16.2.5 | 2 | met | No secret, token, code or person is written to the log. | `TestNoSecretReachesALogAResponseOrAMetric`, `TestNoLogCallNamesAPerson` |
| 16.3.1 | 2 | met | A sign-in leaves an entry that says how it was made, and a refused one a line that says why. | `TestASignInLeavesItsEntry`, `TestASignInKeepsHowThePersonSignedIn` |
| 16.3.2, 16.3.3 | 2 | met | Every request that is refused, for a permission, a limit, a check or a header, has its line with its route and its status. The metrics count them by route and status. | `TestTheRequestLineHoldsTheRoutePatternAndNoQuery`, `TestRequestMetricsUseTheRoutesPatternNeverItsPath` |
| 16.3.4 | 2 | met | What fails on the platform's side is in the log with its cause, a certificate that is not trusted too. | `TestTheLogSaysWhyTheDatabaseIsNotReadyWhereReadyzSaysOnlyThat`, `TestAnInternalErrorNamesTheRequestAndNothingElse` |
| 16.4.1 | 2 | met | The writer of the log escapes what it is given, a line break too. | |
| 16.4.2 | 2 | met | The platform's own role can add an entry to the trail and can neither change nor delete one, and the chain is checked each day. [What it does not bound](./40-the-audit-trail.md#what-it-does-not-bound) is the database's owner. | `TestTheAppCannotChangeAnEntry`, `TestAlteringOneEntryFailsTheScheduledCheck` |
| 16.4.3 | 2 | met by the deployment | The cluster ships the standard output of the pods to where logs are kept. | |
| 16.5.1 | 2 | met | A failure answers the number of its request, and the cause is in the log under it. | `TestAnInternalErrorNamesTheRequestAndNothingElse` |
| 16.5.2 | 2 | met | With the provider away, nobody signs in, and a session goes on until its tokens need a refresh and is kept until the provider is back; with an issuer away, its exchanges are refused; with the database away, the pod says it is not ready. | `TestOnlyAProviderThatIsAwayHoldsTheOtherSessionsRefreshes`, `TestAnIssuerThatDoesNotAnswerFailsClosed`, `TestReadyzFollowsTheDatabaseTheServerServesFrom` |
| 16.5.3 | 2 | met | A role or a project that cannot be read refuses the request, and an act that fails is undone whole. | `TestARoleThatCannotBeReadIsNeverAnOpenDoor`, `TestARouteWhoseProjectAndRoleCannotBeReadIsNeverAnOpenDoor`, `TestAnActWhoseEntryFailsIsUndone` |
| 16.5.4 | 3 | met | A panic ends the request, the task or the read it happened in, is logged with its stack, and leaves the platform running. | `TestATaskThatPanicsIsLoggedAndBegunAgain`, `TestAPendingRunWhoseReadPanicsIsLeftUnreadAndTheNextIsRead`, `TestNoPersonReachesTheLog` |

## V17 WebRTC

| Requirement | Level | Answer | What holds | Tests |
| --- | --- | --- | --- | --- |
| V17 | 2 | does not apply | There is no WebRTC. | |

## Next

[How the platform is built](../95-reference/40-architecture.md)
