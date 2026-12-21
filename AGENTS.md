# AGENTS.md

- Use English for project artifacts and follow CONTRIBUTING.md.
- Develop on task branches based on `stage`. Integrate task branches into
  `stage` locally and open release PRs only from `stage` to `main`.
  The maintainer merges release PRs.
- Open a release PR only after the maintainer confirms that `make test`
  passed locally on the exact revision to be proposed. If the PR head
  changes, obtain a fresh local pass. Hand the PR to the maintainer for
  approval only when all CI workflows and checks for its current head
  commit have passed.
- Before requesting release approval, verify that the CI `image` job built
  the candidate for `linux/amd64` and `linux/arm64`, and confirm that the
  publishing workflow has `packages: write` and that this repository has
  write access to the target GHCR package. Resolve failures and access
  blockers before requesting approval.
- Publish after CI succeeds on the merged `main` commit. Share the image
  digest only after `Publish image` succeeds and verifies both platforms
  in the published image index. Investigate and resolve any failure before
  reporting the release complete.
- Use Docker Compose for all project tooling. The maintainer runs container
  commands, Make targets, tests and other heavy operations. Reuse the hub's
  dev stack and keep files inside the workspace.
- Test first. Run the failing test before implementing the behavior.
- Never read or edit runtime env files or credentials. Commit only
  `.env.example`. Keep `envs/secrets/`, local env files and key files out of
  Git and the Docker build context.
- Record architectural decisions in `docs/adr/`.
