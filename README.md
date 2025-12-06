# 📦 Pod: Git Worktree Manager

Pod is a lightweight CLI tool to manage git worktrees efficiently. It allows you to create isolated development environments (pods) for branches and PRs, keeping your main working directory clean.

## Features

- **🚀 Isolated Environments**: Create a new folder for every branch/PR.
- **⚡️ Fast Context Switching**: Switch between pods instantly.
- **🛡 Safety First**: Prevents accidental deletion of your main repository.
- **🧠 Editor Integration**: Opens your favorite editor (`POD_EDITOR`) automatically.
- **📄 Config Replication**: Automatically copies untracked `.env` files (e.g., `.env.local`) to new pods.

## Installation

1. Clone the repository.
2. Build and install:
   ```bash
   go build -o pod main.go
   sudo mv pod /usr/local/bin/
   ```

## Usage

### Create a New Pod
Create a new branch and a dedicated worktree:
```bash
pod new feature/my-new-feature
# or
pod n feature/my-new-feature
```

### Checkout a PR
Fetch a Pull Request and open it in a new pod:
```bash
pod pr 123
# or select from list
pod pr
```

### Switch Pods
List available pods and switch to one:
```bash
pod switch
# or
pod s
```
To jump directly:
```bash
pod s feature-name
```
(Using `pod s` spawns a new shell. Type `exit` or `Ctrl+D` to return to the previous session.)

### Remove a Pod
Delete a worktree and its directory safely.

**From outside:**
```bash
pod rm feature-name
```

**From inside the pod:**
```bash
pod rm .
```
(This will safely remove the current worktree and automatically close your shell session!)

## Configuration

Set the `POD_EDITOR` environment variable to your preferred editor (default: `antigravity`).

```bash
export POD_EDITOR="code"
```
