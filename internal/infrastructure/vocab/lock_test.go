package vocabfs_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/wixregiga/arclint/internal/domain/vocab"
	vocabfs "github.com/wixregiga/arclint/internal/infrastructure/vocab"
)

func TestCrossProcessRecordingLockSerializesWriters(t *testing.T) {
	if os.Getenv("ARCLINT_TEST_LOCK_HELPER") == "1" {
		root := os.Getenv("ARCLINT_TEST_LOCK_ROOT")
		rec, err := vocab.NewDomainRecording(vocab.DefaultDomainRecordingPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := vocabfs.WithRecordingLock(root, rec, func() error {
			if _, err := os.Stdout.WriteString("LOCKED\n"); err != nil {
				return err
			}
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return
	}

	root := t.TempDir()
	rec, err := vocab.NewDomainRecording(vocab.DefaultDomainRecordingPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rec.Path()), []byte("project: demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessRecordingLockSerializesWriters$")
	cmd.Env = append(os.Environ(), "ARCLINT_TEST_LOCK_HELPER=1", "ARCLINT_TEST_LOCK_ROOT="+root)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "LOCKED\n" {
		t.Fatalf("helper failed to signal lock acquisition: line=%q err=%v", line, err)
	}

	acquired := make(chan error, 1)
	go func() {
		acquired <- vocabfs.WithRecordingLock(root, rec, func() error { return nil })
	}()

	select {
	case err := <-acquired:
		t.Fatalf("expected parent to block while child holds recording lock, got early return err=%v", err)
	case <-time.After(120 * time.Millisecond):
	}

	if _, err := stdin.Write([]byte("release\n")); err != nil {
		t.Fatal(err)
	}
	_ = stdin.Close()

	select {
	case err := <-acquired:
		if err != nil {
			t.Fatalf("parent lock failed after child release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("parent did not acquire lock after child released it")
	}
}
