# SA2 CLI v0.1.1

自动安装sa2-cli中的skills

Installing the GitHub source archive with npm now copies missing SA2 skills into the project's `.agents/skills` directory. Existing skills with the same names are preserved. The `sa2` executable is available for macOS Intel, macOS Apple Silicon, Linux x64, and Windows x64. This release is distributed on GitHub, not the npm registry.

The CLI contract is ahead of the API currently deployed at `https://sa2.mentorx.org`. File direct-upload and school reference operations are missing there, and several other deployed schemas differ. Those commands may fail until the API deployment catches up. Use `--api-url` to connect to a compatible deployment.
