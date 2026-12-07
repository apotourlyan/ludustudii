#!/usr/bin/env bash
# Fails if a Markdown line, a line of the API spec or a comment runs past 80
# columns (make line-width-check). The rules and their exemptions are in
# frontend/tools/line-width-check.ts, which Node runs from the repository
# root over the files git lists, tracked or untracked but not ignored. Every
# violation is reported before the script fails.
#
# Environment: FRONTEND_TOOLS_DIR.
set -euo pipefail

node "$FRONTEND_TOOLS_DIR/line-width-check.ts"
