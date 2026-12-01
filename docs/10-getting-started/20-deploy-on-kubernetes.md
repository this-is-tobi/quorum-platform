# Deploy on Kubernetes

On a cluster the platform signs people in through your OpenID Connect provider, and never on its own: a pod is reached from the network, and the one-time code of a single machine is for a console nobody else can read. This page starts on the provider's side, with the Keycloak client the platform signs in through and the two secrets it reads. The chart that deploys the platform, and its database, arrive with the parts of this page that follow.

## The Keycloak client

In the realm people sign in to, create a client: `Clients`, then `Create client`.

| Setting | Value | Why |
| --- | --- | --- |
| Client type | `OpenID Connect` | |
| Client ID | `quorum-platform` | The default of `QUORUM_PLATFORM_OIDC_CLIENT_ID` |
| Client authentication | On | The client is confidential: the platform holds its secret, and the browser never holds a token |
| Authentication flow | `Standard flow` alone | The authorization code flow. Direct access grants, the implicit flow, service accounts, the device grant and CIBA stay off |
| PKCE method | `S256` | Under `Advanced`, the setting `Proof Key for Code Exchange Code Challenge Method`. The platform refuses to start against a provider that does not state S256 |
| Valid redirect URIs | `https://platform.example.com/auth/callback` | Exactly this one: no wildcard, no other path |
| Valid post logout redirect URIs | `https://platform.example.com/` | Where Keycloak sends a person who signed out |
| Web origins | none | The platform's page never calls Keycloak, so no origin may |

Under `Credentials`, the client authenticator is `Client Id and Secret`, which the platform sends as HTTP Basic. Copy the secret: it is the first of the two below.

Then in `Realm settings`, `Tokens`, under the refresh tokens:

| Setting | Value |
| --- | --- |
| Revoke Refresh Token | On |
| Refresh Token Max Reuse | `0` |

A refresh token is then used once. The platform keeps the one each refresh rotates in, and a copy presented a second time ends that sign-in at Keycloak. The access token's lifespan, 5 minutes by default, is the longest a person disabled at Keycloak stays signed in to the platform: the platform asks Keycloak again each time the access token expires.

The issuer is the realm's address, `https://keycloak.example.com/realms/example`, which `QUORUM_PLATFORM_OIDC_ISSUER` names exactly. A Keycloak whose certificate chains to a cluster's own CA is reached through `QUORUM_PLATFORM_OIDC_CA_FILE`, a PEM bundle such as trust-manager distributes.

## The two secrets

The platform reads the client's secret and its session key from files, each mounted from a Secret, and never from the environment:

```bash
# The client's secret, as Keycloak shows it under Credentials, written to a file first.
kubectl create secret generic quorum-platform-oidc --from-file=client-secret=./client-secret
# 32 random bytes in base64: they seal the tokens each session keeps.
openssl rand -base64 32 > session-key
kubectl create secret generic quorum-platform-session --from-file=session-key=./session-key
rm client-secret session-key
```

`QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE` and `QUORUM_PLATFORM_SESSION_KEY_FILE` name the mounted files. The white space around what a file holds, such as the line break `echo` writes at its end, is not part of it. Both are checked before the platform binds a port: an empty secret, or a key that is not 32 bytes in base64, is refused with every other setting it refuses. A new session key signs everyone out, as [a new session key](../30-security/30-sign-in.md#a-new-session-key) says.

## Next

[Sign-in and the policy](../30-security/30-sign-in.md)
