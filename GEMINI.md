# Pod Project Context

## Overview
Pod is a CLI tool written in Go for managing Git worktrees. It enables isolated development environments ("pods") for each branch or PR.

## Key Components
- **`main.go`**: Contains all logic. Single-file architecture.
- **`main_test.go`**: Integration tests verifying CLI commands.

## Core Commands
- **`pod new <branch>`**: Creates a new worktree at `../repo-<branch>`.
- **`pod pr <id>`**: Checks out a GitHub PR into a new worktree.
- **`pod switch` (`s`)**: Switches to a pod, spawning a new shell.
- **`pod rm .`**: Safely removes the current pod and exits the shell session.

## Environment Variables
- `POD_EDITOR`: Command to open the editor (default: "antigravity").
- `POD_SHELL`: Internal variable set to "true" inside a pod shell to enable auto-exit on deletion.

## AI Instructions
- When modifying `pod rm`, ALWAYS ensure safety checks for the main repo root are preserved.
- `getMainRepoRoot` is critical for distinguishing the main worktree from others.
- **Documentation**: Keep `README.md` (English) and `README_ja.md` (Japanese) synchronized.
