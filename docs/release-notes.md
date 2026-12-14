# SA2 CLI v0.1.0

This release provides the `sa2` executable for macOS Intel, macOS Apple Silicon, Linux x64, and Windows x64. The source archive can also be installed in a project with npm without publishing to the npm registry. Agent skills are included in the source package and in `agent-cli-usage.zip`.

The CLI contract is ahead of the API currently deployed at `https://sa2.mentorx.org`. File direct-upload and school reference operations are missing there, and several other deployed schemas differ. Those commands may fail until the API deployment catches up. Use `--api-url` to connect to a compatible deployment.
