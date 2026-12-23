## Related Repositories

- Windows-MCP: https://github.com/dsoyet/Windows-MCP
  - Windows desktop automation backend.
- scoop-dev: https://github.com/dsoyet/dev
  - Scoop manifests and application distribution.

When a task requires changes to related repositories:

- Fetch their current source on demand using Git or GitHub CLI.
- Follow each repository's own AGENTS.md and SPEC.md.
- Use temporary working directories when a local checkout is unnecessary.
- Keep changes independently committed in their respective repositories.
- Verify cross-repository compatibility before publishing.
