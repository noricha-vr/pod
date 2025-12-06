package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ▼ 設定: デフォルトのエディタ
// 環境変数 POD_EDITOR があればそちらを優先します
const DefaultEditor = "antigravity"

func main() {
	if len(os.Args) < 2 {
		printHelp()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "new", "n":
		if len(os.Args) < 3 {
			fmt.Println("Usage: pod new <branch-name>")
			os.Exit(1)
		}
		runNew(os.Args[2])
	case "pr":
		runPr()
	case "switch", "s":
		runSwitch(os.Args[2:])
	case "ls", "list":
		runList()
	case "clean", "rm":
		runClean(os.Args[2:])
	default:
		printHelp()
	}
}

func printHelp() {
	fmt.Println("📦 Pod: Git Worktree Manager")
	fmt.Println("---------------------------------------------------")
	fmt.Println("  pod new <name>  : Create workspace, copy .env, launch App")
	fmt.Println("  pod pr [id]     : Checkout PR, copy .env, launch App")
	fmt.Println("  pod switch (s) [-e] : Switch workspace (spawns new shell, -e to open editor)")
	fmt.Println("  pod ls          : List workspaces")
	fmt.Println("  pod clean (rm)  : Remove workspace")
	fmt.Println("---------------------------------------------------")
}

// ---------------------------------------------------------
// Commands
// ---------------------------------------------------------

func runNew(branchName string) {
	repoRoot := getRepoRoot()
	repoName := filepath.Base(repoRoot)
	// 親ディレクトリに作成: ../repo-branch
	newDir := filepath.Join(filepath.Dir(repoRoot), fmt.Sprintf("%s-%s", repoName, branchName))

	fmt.Printf("🚀 Deploying Pod: %s\n", branchName)

	// Worktree作成 (-b でブランチも作成)
	mustRun("git", "worktree", "add", "-b", branchName, newDir)

	// .env コピー
	copyEnvFiles(repoRoot, newDir)

	// アプリ起動
	openEditor(newDir)
}

func runPr() {
	prNum := ""
	if len(os.Args) > 2 {
		prNum = os.Args[2]
	} else {
		// 引数がなければ fzf で選択
		out, err := runCommandWithOutput("gh", "pr", "list", "--limit", "30")
		if err != nil {
			fmt.Println("Error fetching PR list. Is 'gh' installed?")
			return
		}
		selected := selectItem("Select PR to Review", out)
		if selected == "" {
			return // キャンセル
		}
		fields := strings.Fields(selected)
		if len(fields) > 0 {
			prNum = fields[0]
		}
	}

	if prNum == "" {
		return
	}

	repoRoot := getRepoRoot()
	repoName := filepath.Base(repoRoot)
	branchName := fmt.Sprintf("pr-%s", prNum)
	newDir := filepath.Join(filepath.Dir(repoRoot), fmt.Sprintf("%s-%s", repoName, branchName))

	fmt.Printf("🚀 Deploying PR Pod #%s...\n", prNum)

	// PRをfetch (強制上書き)
	mustRun("git", "fetch", "origin", fmt.Sprintf("pull/%s/head:%s", prNum, branchName), "--force")

	// Worktree作成 (既にディレクトリがある場合のエラーは許容して進む)
	err := run("git", "worktree", "add", newDir, branchName)
	if err != nil {
		fmt.Println("⚠️  Worktree might already exist. Opening existing pod.")
	}

	copyEnvFiles(repoRoot, newDir)
	openEditor(newDir)
}

func runSwitch(args []string) {
	wtList := getWorktrees()

	targetArg := ""
	openEd := false
	for _, arg := range args {
		if arg == "-e" || arg == "--editor" {
			openEd = true
		} else {
			targetArg = arg
		}
	}

	selected := ""
	if targetArg != "" {
		selected = findMatch(wtList, targetArg)
	}

	if selected == "" {
		selected = selectItem("Select Pod to Switch", wtList)
	}

	if selected == "" {
		return
	}

	path := strings.Fields(selected)[0]
	targetName := filepath.Base(path)
	fmt.Printf("📂 Entering Pod: %s\n", targetName)
	fmt.Println("💡 Type 'exit' or Ctrl+D to return to the main ship.")

	if openEd {
		openEditor(path)
	}

	// ディレクトリ移動した新しいシェルを起動
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	cmd := exec.Command(shell)
	cmd.Dir = path
	cmd.Env = append(os.Environ(), "POD_SHELL=true")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
}

func runList() {
	fmt.Println(getWorktrees())
}

func runClean(args []string) {
	wtList := getWorktrees()
	targetArg := ""
	if len(args) > 0 {
		targetArg = args[0]
	}

	selected := ""
	if targetArg == "." {
		// Resolve current directory to absolute path
		wd, err := os.Getwd()
		if err == nil {
			// Resolve symlinks just in case
			if evalWd, err := filepath.EvalSymlinks(wd); err == nil {
				wd = evalWd
			}

			// Find the worktree that CONTAINS the current directory
			lines := strings.Split(wtList, "\n")
			for _, line := range lines {
				fields := strings.Fields(line)
				if len(fields) == 0 {
					continue
				}
				wtPath := fields[0]

				// Resolve symlinks for worktree path too for comparison
				if evalWtPath, err := filepath.EvalSymlinks(wtPath); err == nil {
					wtPath = evalWtPath
				}

				// Check if wd IS wtPath or wd IS INSIDE wtPath
				if wd == wtPath || strings.HasPrefix(wd, wtPath+string(os.PathSeparator)) {
					selected = line
					break
				}
			}
			if selected == "" {
				fmt.Printf("❌ Current directory (%s) is not inside a known pod.\n", wd)
				return
			}
		}
	} else if targetArg != "" {
		selected = findMatch(wtList, targetArg)
	}

	if selected == "" {
		selected = selectItem("Select Pod to DESTROY", wtList)
	}

	if selected == "" {
		return
	}
	path := strings.Fields(selected)[0]
	fmt.Printf("🗑  Destroying Pod: %s\n", path)

	// If we are deleting the current working directory (or a parent of it)
	isCurrent := false
	mainRepoRoot := getMainRepoRoot()

	if cwd, _ := os.Getwd(); strings.HasPrefix(cwd, path) {
		isCurrent = true

		// SAFETY CHECK: Do not delete if the path is the repo root
		if path == mainRepoRoot {
			fmt.Printf("❌ Safety verification failed: Cannot delete the main repository root (%s).\n", path)
			fmt.Println("   Use 'git worktree remove' manually if you really intend to do this.")
			return
		}

		// Change to repo root to execute removal safely
		if err := os.Chdir(mainRepoRoot); err != nil {
			fmt.Printf("⚠️  Failed to move to repo root: %v\n", err)
			return
		}
	}

	// git worktree remove
	err := run("git", "worktree", "remove", path, "--force")
	if err != nil {
		fmt.Printf("❌ 'git worktree remove' failed. Aborting deletion of files for safety.\n")
		// If we failed, we should NOT delete the files.
		return
	}

	// ディレクトリの実体を削除
	os.RemoveAll(path)
	fmt.Println("✨ Cleaned up.")

	// If we were in a pod shell and deleted the current pod, exit the shell
	if isCurrent && os.Getenv("POD_SHELL") == "true" {
		fmt.Println("👋 Closing session...")
		if p, err := os.FindProcess(os.Getppid()); err == nil {
			p.Signal(syscall.SIGHUP)
		}
	}
}

// ---------------------------------------------------------
// Helpers
// ---------------------------------------------------------

func getEditorCommand() string {
	// 環境変数があればそれを優先
	if env := os.Getenv("POD_EDITOR"); env != "" {
		return env
	}
	return DefaultEditor
}

func getRepoRoot() string {
	out, err := runCommandWithOutput("git", "rev-parse", "--show-toplevel")
	if err != nil {
		fmt.Println("❌ Error: Not inside a git repository.")
		os.Exit(1)
	}
	return strings.TrimSpace(out)
}

func getMainRepoRoot() string {
	out, err := runCommandWithOutput("git", "worktree", "list")
	if err != nil {
		return getRepoRoot() // fallback
	}
	lines := strings.Split(out, "\n")
	if len(lines) > 0 {
		return strings.Fields(lines[0])[0]
	}
	return getRepoRoot()
}

func getWorktrees() string {
	out, _ := runCommandWithOutput("git", "worktree", "list")
	return out
}

func copyEnvFiles(srcDir, destDir string) {
	// Find all files starting with .env in the source directory
	matches, err := filepath.Glob(filepath.Join(srcDir, ".env*"))
	if err != nil {
		fmt.Printf("⚠️  Error globbing .env files: %v\n", err)
		return
	}

	for _, srcPath := range matches {
		filename := filepath.Base(srcPath)

		// Check if file is tracked by git
		// git ls-files --error-unmatch <file> returns exit code 0 if tracked, 1 if not.
		// We only want to copy UNTRACKED files.
		cmd := exec.Command("git", "ls-files", "--error-unmatch", srcPath)
		// We need to run this command inside the repo root (srcDir)
		cmd.Dir = srcDir
		err := cmd.Run()

		if err == nil {
			// This means exit code 0 -> File IS tracked.
			// Git worktree handles tracked files, so we SKIP.
			// fmt.Printf("ℹ️  Skipping tracked file: %s\n", filename)
			continue
		}

		// If err != nil, it likely means exit code 1 -> File is untracked (or ignored).
		// Proceed to copy.

		destPath := filepath.Join(destDir, filename)
		copyFile(srcPath, destPath)
		fmt.Printf("📄 Copied untracked config: %s\n", filename)
	}
}

func copyFile(src, dest string) {
	srcFile, err := os.Open(src)
	if err != nil {
		return
	}
	defer srcFile.Close()

	destFile, err := os.Create(dest)
	if err != nil {
		fmt.Printf("⚠️  Failed to create copy %s: %v\n", dest, err)
		return
	}
	defer destFile.Close()

	if _, err := io.Copy(destFile, srcFile); err != nil {
		fmt.Printf("⚠️  Failed to copy content to %s: %v\n", dest, err)
	}
}

func openEditor(dir string) {
	editorEnv := getEditorCommand()
	fmt.Printf("✨ Opening %s...\n", editorEnv)

	parts := strings.Fields(editorEnv)
	if len(parts) == 0 {
		return
	}

	cmdName := parts[0]
	args := parts[1:]
	// Append target directory to args
	args = append(args, ".")

	cmd := exec.Command(cmdName, args...)
	cmd.Dir = dir

	if err := cmd.Start(); err != nil {
		fmt.Printf("❌ Failed to launch editor: %v\n", err)
		fmt.Println("   (Check if the command exists or install the 'Antigravity' editor)")
	}
}

func selectItem(header string, input string) string {
	// Try fzf first
	if _, err := exec.LookPath("fzf"); err == nil {
		return runFzf(header, input)
	}

	// Fallback to simple text menu
	lines := strings.Split(strings.TrimSpace(input), "\n")
	if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
		return ""
	}

	fmt.Printf("\n--- %s ---\n", header)
	for i, line := range lines {
		fmt.Printf("[%d] %s\n", i+1, line)
	}
	fmt.Print("Select number (0 to cancel): ")

	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		text := strings.TrimSpace(scanner.Text())
		choice, err := strconv.Atoi(text)
		if err == nil && choice > 0 && choice <= len(lines) {
			return lines[choice-1]
		}
	}
	return ""
}

func runFzf(header string, input string) string {
	cmd := exec.Command("fzf", "--height", "40%", "--reverse", "--header", header)
	cmd.Stdin = strings.NewReader(input)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func findMatch(wtList string, query string) string {
	lines := strings.Split(wtList, "\n")
	for _, line := range lines {
		// line struct: /path/to/dir  commit-hash [branch-name]
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		path := fields[0]
		dirName := filepath.Base(path)

		// Check directory name match
		if dirName == query {
			return line
		}
		// Check branch name match (if present)
		if len(fields) >= 3 {
			// Extract branch name from [branch]
			branchPart := fields[len(fields)-1]
			if strings.HasPrefix(branchPart, "[") && strings.HasSuffix(branchPart, "]") {
				branchName := branchPart[1 : len(branchPart)-1]
				if branchName == query {
					return line
				}
			}
		}
	}
	return ""
}

func runCommandWithOutput(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	return string(out), err
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func mustRun(name string, args ...string) {
	err := run(name, args...)
	if err != nil {
		os.Exit(1)
	}
}
