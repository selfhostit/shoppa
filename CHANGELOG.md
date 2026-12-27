# Changelog

What changed in each release of Shoppa. Installs update to the newest release; see
[docs/deploy.md](docs/deploy.md#updates-and-versions).

## Unreleased

- The security workflow uses github/codeql-action 4.39.7, which fixes GHSA-r4rr-x8p7-qv2x.
- Images are built with the Go version in `backend/go.mod` (now 1.27.5) instead of the
  one in the build image, so a Go security fix reaches the image with the go.mod bump.
- Go 1.27.5 and golang.org/x/net 0.64.0 (with x/crypto 0.60.0, x/sync 0.25.0, x/sys
  0.50.0 and x/text 0.44.0), which fix GO-2026-7037, GO-2026-7038, GO-2026-7039,
  GO-2026-7049, GO-2026-7051 and GO-2026-7052.
- Guests add as the household does: suggestions while they type, exact products from
  Open Food Facts with their photos, barcode scanning, and several items pasted at once.
  They change the quantity and note of what they added. Their list looks like the
  household's: grouped by section in aisle order, with icons and product photos. The
  household's pinned usual products stay private.
- Guests can add to a list: a new kind of guest link lets them put items on it and tick
  them off. They give a name first, and the household sees "Oma (guest)" next to what they
  added and gets a notification. A guest can take off only what they added themselves.
- Guest links now stop working after 15 days, and a nightly job deletes those that ran
  out; what a guest added stays. Links made before this keep working until stopped.
- Guest links are rate limited, and one link can have at most 50 items on a list.
- Tap a product's photo to see it larger. The server keeps a 400-pixel copy the first
  time someone looks.
- Typed items get an icon and a section from the words in their name: "Yogurt lactose
  free" is a yoghurt, "chicken breast small" a chicken breast. The most specific match
  wins.
- Pick any item's section and icon by hand. The choice is kept by the item's name, for
  the whole household, and wins over the automatic one.
- A light, dark or like-the-phone look, in Me, kept on each phone.
- golang.org/x/net 0.62.0, which fixes GO-2026-6860.
- SECURITY.md: how to report a problem privately, and how quickly fixes ship.
- Security scans on every pull request and every Monday: CodeQL, govulncheck, Grype
  (web and worker dependencies, released images), dependency review and gitleaks.
- The containers' filesystems are read-only apart from `pb_data` and `/tmp`.
- The compose file follows the major version (`:0`) instead of `:latest`, and the
  installer fetches the compose files of the newest release instead of `main`.

## 0.1.0 (2026-11-04)

- Releases: a `vX.Y.Z` tag publishes `:X.Y.Z`, `:X.Y`, `:X` and `:latest`, and installs follow
  `:latest`, so they only update to a release. `main` publishes `:edge`.
- Every published image has a signed provenance attestation (`gh attestation verify`).
- Security and maintenance section in the README.
- A fresh install asks for a one-time setup code on the first-run screen.
- Sign-ins and first-run setup are rate limited; the web app sends a Content Security Policy.
- The containers drop every Linux capability and can't gain new privileges.
- GitHub Actions are pinned to commit hashes, and workflow tokens are read-only by default.
