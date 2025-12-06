package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPodIntegration runs a full scenario testing the pod CLI tool.
func TestPodIntegration(t *testing.T) {
	// 1. Setup Environment
	tempDir, err := os.MkdirTemp("", "pod-test-env")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir) // Cleanup

	// Create "repo" dir which will be our main repo
	repoDir := filepath.Join(tempDir, "repo")
	if err := os.Mkdir(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Initialize git repo
	runCmd(t, repoDir, "git", "init")
	runCmd(t, repoDir, "touch", "README.md")
	runCmd(t, repoDir, "git", "add", "README.md")
	runCmd(t, repoDir, "git", "commit", "-m", "Initial commit")

	// Create .env file to test copying (untracked)
	runCmd(t, repoDir, "touch", ".env")

	// Create .env.local (untracked)
	runCmd(t, repoDir, "touch", ".env.local")

	// Create .env.tracked (tracked)
	runCmd(t, repoDir, "touch", ".env.tracked")
	runCmd(t, repoDir, "git", "add", ".env.tracked")
	runCmd(t, repoDir, "git", "commit", "-m", "Add tracked env file")

	// 2. Build 'pod' binary
	podBinary := filepath.Join(tempDir, "pod-cli")
	// We assume we are running go test in the project root where main.go resides
	buildCmd := exec.Command("go", "build", "-o", podBinary, "main.go")
	if err := buildCmd.Run(); err != nil {
		t.Fatalf("Failed to build pod binary: %v", err)
	}

	// Helper to run pod command
	runPod := func(dir string, args ...string) (string, error) {
		cmd := exec.Command(podBinary, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "POD_EDITOR=true") // Mock editor to just exit success
		// Mock SHELL for 'pod switch' to just exit immediately
		cmd.Env = append(cmd.Env, "SHELL=true")

		var out bytes.Buffer
		var stderr bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		err := cmd.Run()
		if err != nil {
			return "", fmt.Errorf("command failed: %v, stderr: %s", err, stderr.String())
		}
		return out.String(), nil
	}

	// 3. Test `pod new`
	t.Log("Testing pod new...")
	newBranch := "feature-x"
	_, err = runPod(repoDir, "new", newBranch)
	if err != nil {
		t.Fatalf("pod new failed: %v", err)
	}

	// Verify directory exists
	expectedDir := filepath.Join(tempDir, "repo-"+newBranch)
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Fatalf("Expected pod directory %s does not exist", expectedDir)
	}

	// Verify .env copied (untracked)
	if _, err := os.Stat(filepath.Join(expectedDir, ".env")); os.IsNotExist(err) {
		t.Errorf(".env was not copied to new pod")
	}

	// Verify .env.local copied (untracked)
	if _, err := os.Stat(filepath.Join(expectedDir, ".env.local")); os.IsNotExist(err) {
		t.Errorf(".env.local was not copied to new pod")
	}

	// Verify .env.tracked exists (via git worktree, BUT copyEnvFiles should have skipped it)
	// We check if it exists (it should)
	if _, err := os.Stat(filepath.Join(expectedDir, ".env.tracked")); os.IsNotExist(err) {
		t.Errorf(".env.tracked does not exist in new pod")
	}

	// 4. Test `pod ls`
	t.Log("Testing pod ls...")
	out, err := runPod(repoDir, "ls")
	if err != nil {
		t.Fatalf("pod ls failed: %v", err)
	}
	if !strings.Contains(out, fmt.Sprintf("repo-%s", newBranch)) {
		t.Errorf("pod ls output missing new branch: %s", out)
	}

	// 5. Test `pod switch` (by name)
	t.Log("Testing pod switch...")
	// We can't easily interactive test, but we can verify it doesn't crash
	// and we set SHELL=true so it should exit immediately.
	_, err = runPod(repoDir, "switch", newBranch)
	if err != nil {
		t.Fatalf("pod switch failed: %v", err)
	}

	// 6. Test `pod rm .` (Safety Check - should fail on repo root)
	t.Log("Testing pod rm . safety on repo root...")
	_, err = runPod(repoDir, "rm", ".")
	// It relies on git worktree remove failing or our safety check.
	// We expect output to mention safety failure or git failure.
	// Ideally it should NOT remove the repoDir.
	if _, err := os.Stat(repoDir); os.IsNotExist(err) {
		t.Fatal("Repo dir was DELETED! Safety check failed!")
	}

	// 7. Test `pod rm .` (Success case)
	t.Log("Testing pod rm . inside pod...")
	// We need to be inside the pod dir.
	// Since runPod sets Dir, this mimics being there.
	// NOTE: 'pod sw' spawns a shell, but 'pod rm .' just runs and exits.
	// HACK: To test session termination we would need to mock FindProcess.
	// We will just verify it deletes the directory here.

	// We need to set POD_SHELL=true to trigger that logic, but if we aren't careful
	// it might try to kill the test process?
	// The code kills os.Getppid(). If we run it as a subprocess, the parent is the test runner?
	// Wait, os.Getppid() of the pod process is the test binary.
	// If we run `pod rm .` with POD_SHELL=true, it sends SIGHUP to US (the test runner).
	// usage: `exec.Command` spawns a child. Its ppid is this test process.
	// If we want to avoid killing the test, we shouldn't set POD_SHELL=true for this specific test case,
	// OR we assume SIGHUP might terminate the test if not handled.
	// Let's NOT set POD_SHELL=true for this integration test to be safe,
	// verifying directory removal is enough for "rm ." logic.

	_, err = runPod(expectedDir, "rm", ".")
	if err != nil {
		t.Fatalf("pod rm . failed: %v", err)
	}

	// Verify directory is gone
	if _, err := os.Stat(expectedDir); !os.IsNotExist(err) {
		t.Errorf("Pod directory %s was NOT deleted", expectedDir)
	}

	// 8. Test `pod rm` explicitly (cleanup)
	// Create another one to test explicit rm
	runPod(repoDir, "new", "feature-y")
	featureYDir := filepath.Join(tempDir, "repo-feature-y")
	if _, err := os.Stat(featureYDir); os.IsNotExist(err) {
		t.Fatalf("Setup for explicit rm failed")
	}

	t.Log("Testing pod rm <name>...")
	_, err = runPod(repoDir, "rm", featureYDir) // can pass path or selection logic
	// The rm command implementation tries findMatch logic.
	// If we pass the full path, it might work if findMatch handles it?
	// findMatch handles directory basename or branch name.
	// Let's pass the basename or "feature-y"

	// The current implementation of runClean:
	// targetArg != "" -> findMatch(wtList, targetArg)
	// findMatch checks dirName == query or branchName == query.

	// Let's try passing "repo-feature-y" (basename)
	dirName := filepath.Base(featureYDir) // likely "repo-feature-y"
	_, err = runPod(repoDir, "rm", dirName)
	if err != nil {
		t.Fatalf("pod rm %s failed: %v", dirName, err)
	}

	if _, err := os.Stat(featureYDir); !os.IsNotExist(err) {
		t.Errorf("Pod directory %s was NOT deleted by explicit name", featureYDir)
	}
}

func runCmd(t *testing.T, dir string, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Command %s %v failed in %s: %v\nOutput: %s", name, args, dir, err, out)
	}
}

func TestCopyEnvFiles(t *testing.T) {
	// Setup temp repo
	tempDir, err := os.MkdirTemp("", "pod-test-unit")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	srcDir := filepath.Join(tempDir, "src")
	destDir := filepath.Join(tempDir, "dest")
	if err := os.Mkdir(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Init git in src
	runCmd(t, srcDir, "git", "init")
	runCmd(t, srcDir, "git", "config", "user.email", "you@example.com")
	runCmd(t, srcDir, "git", "config", "user.name", "Your Name")

	// 1. Untracked .env -> Should copy
	os.WriteFile(filepath.Join(srcDir, ".env"), []byte("FOO=1"), 0644)

	// 2. Untracked .env.local -> Should copy
	os.WriteFile(filepath.Join(srcDir, ".env.local"), []byte("BAR=2"), 0644)

	// 3. Tracked .env.tracked -> Should SKIP (assume git handles it)
	trackedFile := filepath.Join(srcDir, ".env.tracked")
	os.WriteFile(trackedFile, []byte("BAZ=3"), 0644)
	runCmd(t, srcDir, "git", "add", ".env.tracked")
	runCmd(t, srcDir, "git", "commit", "-m", "add tracked")

	// 4. Ignored .env.ignored -> Should copy (it's untracked)
	ignoredFile := filepath.Join(srcDir, ".env.ignored")
	os.WriteFile(ignoredFile, []byte("QUX=4"), 0644)
	os.WriteFile(filepath.Join(srcDir, ".gitignore"), []byte(".env.ignored"), 0644)
	// Even if it is ignored, git ls-files --error-unmatch will fail (exit 1) because it is validly excluded?
	// Actually git ls-files --error-unmatch checking depends if it is in the index.
	// If it is ignored, it is NOT in the index. So it returns 1.
	// So our logic will copy it. This is desired behavior for local config.

	// RUN THE FUNCTION
	copyEnvFiles(srcDir, destDir)

	// ASSERTIONS
	checkFile := func(name string, shouldExist bool) {
		path := filepath.Join(destDir, name)
		_, err := os.Stat(path)
		exists := !os.IsNotExist(err)
		if exists != shouldExist {
			t.Errorf("File %s expectation failed: exists=%v, want=%v", name, exists, shouldExist)
		}
	}

	checkFile(".env", true)
	checkFile(".env.local", true)
	checkFile(".env.tracked", false) // Should be skipped by our function
	checkFile(".env.ignored", true)
}
