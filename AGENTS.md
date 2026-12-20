# AGENTS.md

- Use English for project artifacts and follow CONTRIBUTING.md.
- Develop on task branches based on `stage`. Integrate task branches into
  `stage` locally and open release PRs only from `stage` to `main`.
  The maintainer merges release PRs.
- Use Docker Compose for all project tooling. The maintainer runs container
  commands, Make targets, tests and other heavy operations. Reuse the hub's
  dev stack and keep files inside the workspace.
- Test first. Run the failing test before implementing the behavior.
- Never read or edit runtime env files or credentials. Commit only
  `.env.example`. Keep `envs/secrets/`, local env files and key files out of
  Git and the Docker build context.
- Record architectural decisions in `docs/adr/`.
