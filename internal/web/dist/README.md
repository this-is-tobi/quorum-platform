This folder holds what the binary carries of the web app. `make web` builds the
app into `app/` here, and `//go:embed all:dist` takes it into the binary.

`app/` is not committed: it is what `make web` writes, and Vite empties it before
each build. This file is, so that the embed always finds something. A binary built
while `app/` is empty serves the API, and answers the app's shell with 503 and the
two commands that fix it: `make web`, then `make build`.
