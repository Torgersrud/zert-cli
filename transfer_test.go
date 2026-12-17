package main

// The transfer module's own suite — the one place the copy stream's shared
// rules are pinned at their owner's interface, transferFromVM and
// transferToVM. The module never talks to the door — its caller has
// already resolved credentials and the machine — so these tests need no
// API fake, only the sshPath fake-ssh seam and a codec standing in for a
// copy path's local half. What a customer sees through each command
// (wordings, exit codes, the streams themselves) stays pinned by that
// command's own suite; a rule here is pinned once instead of per path.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// streamFile writes body to the file the fake ssh replays on stdout — the
// vm-bound stream of one transfer, codec-agnostic: raw bytes, no tar.
func streamFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "stream.bin")
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

// runTransferFromVM wires one transferFromVM call against the fake ssh:
// stdoutPath is what the child streams back, exit the child's exit code,
// and codec/wording the copy path's local half. Credentials and machine
// are taken as resolved — the module asks nothing of the door.
func runTransferFromVM(t *testing.T, stdoutPath, exit string, codec func(io.Reader) error, wording func(error) error) (compressed int64, err error) {
	t.Helper()
	t.Setenv("FAKE_SSH_STDOUT", stdoutPath)
	fakeSSHStreamingStdout(t)
	if exit != "" {
		t.Setenv("FAKE_SSH_EXIT", exit)
	}
	return transferFromVM(
		vmLink{creds: &Credentials{Host: "transfer.test", Token: testToken},
			vm: &vmRow{SandboxID: "vmlive", Live: true}},
		"tar -czf - -C ~ -- 'out'",
		os.Stderr,
		codec,
		wording,
	)
}

// runTransferToVM wires one transferToVM call against the fake ssh: stream
// is the child's data behaviour (one of the stream* constants), exit the
// child's exit code, and pack/wording the copy path's local half.
// Credentials and machine are taken as resolved — the module asks nothing
// of the door.
func runTransferToVM(t *testing.T, stream, exit string, pack func(io.Writer) error, wording func(error) error) (compressed int64, err error) {
	t.Helper()
	fakeSSHScript(t, stream)
	if exit != "" {
		t.Setenv("FAKE_SSH_EXIT", exit)
	}
	return transferToVM(
		vmLink{creds: &Credentials{Host: "transfer.test", Token: testToken},
			vm: &vmRow{SandboxID: "vmlive", Live: true}},
		"tar -xzf - -C ~",
		io.Discard,
		os.Stderr,
		pack,
		wording,
	)
}

// TestTransferFromVMChildExitOutranksCodec pins the precedence rule: the
// child's exit code wins even when the codec also failed (ADR-0003).
func TestTransferFromVMChildExitOutranksCodec(t *testing.T) {
	sentinel := errors.New("truncated stream")
	compressed, err := runTransferFromVM(t, streamFile(t, "stream bytes"), "1",
		func(r io.Reader) error {
			_, _ = io.ReadAll(r) // the whole stream crossed before the failure
			return sentinel
		},
		func(e error) error { return fmt.Errorf("extracting ~/out: %w", e) })
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("the child's exit code must outrank the codec's failure, got %v", err)
	}
	if compressed != int64(len("stream bytes")) {
		t.Fatalf("compressed = %d, want the bytes that crossed the pipe", compressed)
	}
}

// TestTransferFromVMCodecFailureKeepsTheCallersWording pins the other half
// of the rule: a codec failure under a clean child carries the caller's
// wording (ADR-0003).
func TestTransferFromVMCodecFailureKeepsTheCallersWording(t *testing.T) {
	sentinel := errors.New("bad archive")
	_, err := runTransferFromVM(t, streamFile(t, "stream"), "",
		func(r io.Reader) error {
			_, _ = io.ReadAll(r)
			return sentinel
		},
		func(e error) error { return fmt.Errorf("extracting ~/out: %w", e) })
	if !errors.Is(err, sentinel) || !strings.HasPrefix(err.Error(), "extracting ~/out: ") {
		t.Fatalf("a codec failure under a clean child must carry the caller's wording, got %v", err)
	}
}

// TestTransferFromVMClosedPipeIsFallout pins the rule's dismissal: a closed
// pipe under a clean child never fails the copy (ADR-0003).
func TestTransferFromVMClosedPipeIsFallout(t *testing.T) {
	_, err := runTransferFromVM(t, streamFile(t, "stream"), "",
		func(r io.Reader) error {
			_, _ = io.ReadAll(r)
			return io.ErrClosedPipe
		},
		func(e error) error { return e })
	if err != nil {
		t.Fatalf("a closed pipe under a clean child is fallout, not failure, got %v", err)
	}
}

// TestTransferFromVMDrainsTheTailTheCodecLeaves pins the pipe's tail drain:
// the child's copy still finishes, and the drained bytes still count
// (ADR-0003).
func TestTransferFromVMDrainsTheTailTheCodecLeaves(t *testing.T) {
	body := strings.Repeat("z", 256*1024)
	compressed, err := runTransferFromVM(t, streamFile(t, body), "",
		func(r io.Reader) error {
			_, err := io.ReadAll(io.LimitReader(r, 4*1024))
			return err
		},
		func(e error) error { return e })
	if err != nil {
		t.Fatalf("the tail the codec left must not fail the copy: %v", err)
	}
	if compressed != int64(len(body)) {
		t.Fatalf("compressed = %d, want %d: the drained tail still counts", compressed, len(body))
	}
}

// TestTransferFromVMSpawnFailureReleasesTheCodec pins the spawn-failure
// release: no hang, and the spawn failure is the answer (ADR-0003).
func TestTransferFromVMSpawnFailureReleasesTheCodec(t *testing.T) {
	sshPath = filepath.Join(t.TempDir(), "no-such-ssh")
	t.Cleanup(func() { sshPath = "ssh" })

	_, err := transferFromVM(
		vmLink{creds: &Credentials{Host: "transfer.test", Token: testToken},
			vm: &vmRow{SandboxID: "vmlive", Live: true}},
		"tar -czf - -C ~ -- 'out'",
		os.Stderr,
		func(r io.Reader) error { _, _ = io.ReadAll(r); return nil },
		func(e error) error { return e })
	if err == nil || !strings.Contains(err.Error(), "spawn ssh") {
		t.Fatalf("want the spawn failure as the answer, got %v", err)
	}
}

// TestTransferToVMStreamsTheWholeCodecIntoTheChild pins the to-VM happy
// path: the codec's whole output crosses untruncated, and every byte
// counts (ADR-0003).
func TestTransferToVMStreamsTheWholeCodecIntoTheChild(t *testing.T) {
	body := strings.Repeat("u", 128*1024)
	stdinPath := filepath.Join(t.TempDir(), "stream.bin")
	t.Setenv("FAKE_SSH_STDIN", stdinPath)

	compressed, err := runTransferToVM(t, streamRecordStdin, "",
		func(w io.Writer) error {
			_, err := io.WriteString(w, body)
			return err
		},
		func(e error) error { return e })
	if err != nil {
		t.Fatalf("a clean copy must not fail: %v", err)
	}
	got, rerr := os.ReadFile(stdinPath)
	if rerr != nil || string(got) != body {
		t.Fatalf("the child must receive the codec's whole stream, got %d bytes (read err %v)", len(got), rerr)
	}
	if compressed != int64(len(body)) {
		t.Fatalf("compressed = %d, want %d: every byte that entered the pipe counts", compressed, len(body))
	}
}

// TestTransferToVMChildExitOutranksCodec pins the precedence rule on the
// upload side of the seam: the child's exit code wins even when the codec
// also failed (ADR-0003).
func TestTransferToVMChildExitOutranksCodec(t *testing.T) {
	sentinel := errors.New("source vanished mid-pack")
	_, err := runTransferToVM(t, streamSwallowStdin, "1",
		func(w io.Writer) error {
			_, _ = io.WriteString(w, "partial stream")
			return sentinel
		},
		func(e error) error { return fmt.Errorf("packing /abs: %w", e) })
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("the child's exit code must outrank the codec's failure, got %v", err)
	}
}

// TestTransferToVMCodecFailureSurfacesThroughTheChildsReport pins how a
// codec failure reaches the customer on the upload side: through the
// child's "run ssh:" report, the codec's own words kept (ADR-0003).
func TestTransferToVMCodecFailureSurfacesThroughTheChildsReport(t *testing.T) {
	sentinel := errors.New("source vanished mid-pack")
	_, err := runTransferToVM(t, streamSwallowStdin, "",
		func(w io.Writer) error {
			_, _ = io.WriteString(w, "partial stream")
			return sentinel
		},
		func(e error) error { return fmt.Errorf("packing /abs: %w", e) })
	if !errors.Is(err, sentinel) || !strings.HasPrefix(err.Error(), "run ssh: ") {
		t.Fatalf("a codec failure must reach the customer through the child's report, carrying the codec's own words, got %v", err)
	}
}

// TestTransferToVMClosedPipeIsFallout pins the rule's dismissal on the
// upload side: the codec's blocked writes on a closed pipe are fallout
// under a clean child, never failure (ADR-0003).
func TestTransferToVMClosedPipeIsFallout(t *testing.T) {
	_, err := runTransferToVM(t, streamExitRightAway, "",
		func(w io.Writer) error {
			// more than the child's stdin can buffer: some write is
			// always left blocked when the child leaves
			_, err := io.WriteString(w, strings.Repeat("u", 512*1024))
			return err
		},
		func(e error) error { return e })
	if err != nil {
		t.Fatalf("a closed pipe under a clean child is fallout, not failure, got %v", err)
	}
}

// TestTransferToVMSpawnFailureReleasesTheCodec pins the spawn-failure
// release on the upload side: a blocked write fails instead of hanging,
// and the spawn failure is the answer (ADR-0003).
func TestTransferToVMSpawnFailureReleasesTheCodec(t *testing.T) {
	sshPath = filepath.Join(t.TempDir(), "no-such-ssh")
	t.Cleanup(func() { sshPath = "ssh" })

	_, err := transferToVM(
		vmLink{creds: &Credentials{Host: "transfer.test", Token: testToken},
			vm: &vmRow{SandboxID: "vmlive", Live: true}},
		"tar -xzf - -C ~",
		io.Discard,
		os.Stderr,
		func(w io.Writer) error {
			_, err := io.WriteString(w, "stream no child will ever read")
			return err
		},
		func(e error) error { return e })
	if err == nil || !strings.Contains(err.Error(), "spawn ssh") {
		t.Fatalf("want the spawn failure as the answer, got %v", err)
	}
}
