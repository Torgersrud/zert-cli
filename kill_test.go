package main

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

func TestKillRejectsTraversalID(t *testing.T) {
	// validation runs before requireLogin, so no creds are needed here
	if err := cmdKill([]string{"../me"}); err == nil || !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("want invalid-vm-id error, got %v", err)
	}
}

func TestKillMultipleRejectsAnyBadID(t *testing.T) {
	if err := cmdKill([]string{"vm1", "../me"}); err == nil || !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("want invalid-vm-id error, got %v", err)
	}
}

func TestKillEmptyArgumentIsUsage(t *testing.T) {
	if err := cmdKill([]string{""}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("an empty argument must be the usage error, not an id to validate, got %v", err)
	}
}

func TestKillBareKillsTheMachine(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.asleep = []string{"vm3"}
	fs.mu.Unlock()

	if err := cmdKill(nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"vm1", "vm2", "vm3"}
	if got := deletedIDs(t, fs); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("deleted %v, want %v", got, want)
	}
}

func deletedIDs(t *testing.T, fs *fakeServer) []string {
	t.Helper()
	fs.mu.Lock()
	defer fs.mu.Unlock()
	got := append([]string(nil), fs.deleted...)
	sort.Strings(got)
	return got
}

func TestKillAllDeletesEveryVM(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2", "vm3"}
	fs.mu.Unlock()

	if err := cmdKill([]string{"all"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"vm1", "vm2", "vm3"}
	if got := deletedIDs(t, fs); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("deleted %v, want %v", got, want)
	}
}

func TestKillStarIsRejected(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.mu.Unlock()

	if err := cmdKill([]string{"*"}); err == nil {
		t.Fatal("want error for '*', got nil")
	}
	if got := deletedIDs(t, fs); len(got) != 0 {
		t.Fatalf("deleted %v, want none", got)
	}
}

func TestKillAllEmptyIsNoop(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	if err := cmdKill([]string{"all"}); err != nil {
		t.Fatal(err)
	}
	if got := deletedIDs(t, fs); len(got) != 0 {
		t.Fatalf("no vms must mean no DELETEs, got %v", got)
	}
}

func TestKillAllContinuesAfterFailure(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.deleteFail = map[string]int{"vm2": 500}
	fs.mu.Unlock()

	err := cmdKill([]string{"all"})
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("want exit 1 on partial failure, got %v", err)
	}
	got := deletedIDs(t, fs)
	sort.Strings(got)
	if len(got) != 2 || got[0] != "vm1" || got[1] != "vm2" {
		t.Fatalf("every id must be attempted, got %v", got)
	}
}

func TestKillMultipleExplicitIDs(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	if err := cmdKill([]string{"vm1", "vm2"}); err != nil {
		t.Fatal(err)
	}
	got := deletedIDs(t, fs)
	if len(got) != 2 || got[0] != "vm1" || got[1] != "vm2" {
		t.Fatalf("deleted %v, want [vm1 vm2]", got)
	}
}

func TestKillAllPassesStderr(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.deleteFail = map[string]int{"vm1": 401}
	fs.mu.Unlock()

	withNoColor(t, false) // the couplet's colors are part of this pin
	var buf strings.Builder
	err := killIDs(api{host: fs.URL}, &buf, []string{"vm1"})
	if err == nil {
		t.Fatal("want error from failing kill")
	}
	got := buf.String()
	if !strings.Contains(got, "session expired") {
		t.Fatalf("want mapped 401 message on stderr, got %q", got)
	}
	if !strings.Contains(got, "\x1b[31;1mkill vm1 failed: session expired") {
		t.Fatalf("the per-id failure is the couplet: the fact red and bold, got %q", got)
	}
	if !strings.Contains(got, "\x1b[2m  run `zert login`") {
		t.Fatalf("the refusal's way forward must ride the couplet's dim line, got %q", got)
	}
}
