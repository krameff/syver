//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

import (
	"context"
	"errors"
	"os/user"
	"strings"
	"testing"

	"github.com/krameff/syver/util"
)

const nssGroup = "syvernssgrp"

func newGroup(ctx context.Context, name string) *DefGroup {
	return NewDefGroup(ctx, name, nil, util.Config{}).(*DefGroup)
}

// A group os/user does not know, but getent does, exists with its gid.
func TestGroupDirectoryAccountViaGetent(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"group " + nssGroup: {out: nssGroup + ":x:5002:" + nssUser},
		}, 2)}
	})
	g := newGroup(context.Background(), nssGroup)
	exists, err := g.Exists()
	if err != nil || !exists {
		t.Fatalf("Exists() = %v, %v; want true, nil", exists, err)
	}
	gid, err := g.GID()
	if err != nil || gid != 5002 {
		t.Errorf("GID() = %v, %v; want 5002", gid, err)
	}
}

// A local group runs nothing.
func TestGroupLocalRunsNoSubprocess(t *testing.T) {
	local, err := user.LookupGroupId("0")
	if err != nil {
		t.Skipf("no group with gid 0 on this host: %v", err)
	}
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, nil, 2)}
	})
	g := newGroup(context.Background(), local.Name)
	if exists, err := g.Exists(); err != nil || !exists {
		t.Fatalf("Exists() for %s = %v, %v", local.Name, exists, err)
	}
	_, _ = g.GID()
	if got := calls(t, logPath); len(got) != 0 {
		t.Errorf("a local group ran %q; want nothing", got)
	}
}

// getent exits 2: absent, and GID keeps today's UnknownGroupError.
func TestGroupGetentNotFoundIsAbsent(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, nil, 2)}
	})
	g := newGroup(context.Background(), nssGroup)
	exists, err := g.Exists()
	if err != nil || exists {
		t.Fatalf("Exists() = %v, %v; want false, nil when getent exits 2", exists, err)
	}
	if _, err := g.GID(); !groupLookupFoundNothing(err) {
		t.Errorf("GID() error = %v; want today's user.UnknownGroupError", err)
	}
}

// `group: "0"` must not match the gid-0 group through getent's numeric answer.
func TestGroupGetentNumericNameRejected(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"group 0": {out: "root:x:0:"},
		}, 2)}
	})
	exists, err := newGroup(context.Background(), "0").Exists()
	if err != nil || exists {
		t.Fatalf("Exists() for \"0\" = %v, %v; want false, nil", exists, err)
	}
}

// A group lookup that did not answer is an error, not "absent", and the
// check's context reaches it.
func TestGroupGetentFailureIsError(t *testing.T) {
	t.Run("exit 1", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, nil, 1)}
		})
		exists, err := newGroup(context.Background(), nssGroup).Exists()
		if err == nil || exists {
			t.Fatalf("Exists() = %v, %v; want an error for getent exit 1", exists, err)
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"group " + nssGroup: {out: nssGroup + ":x:5002:"},
			}, 2)}
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		exists, err := newGroup(ctx, nssGroup).Exists()
		if !errors.Is(err, context.Canceled) || exists {
			t.Fatalf("Exists() = %v, %v; want false, context.Canceled", exists, err)
		}
	})
}

// One lookup per group resource, not one per attribute.
func TestGroupLookupMemoised(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"group " + nssGroup: {out: nssGroup + ":x:5002:"},
		}, 2)}
	})
	g := newGroup(context.Background(), nssGroup)
	_, _ = g.Exists()
	_, _ = g.GID()
	if got := calls(t, logPath); len(got) != 1 {
		t.Errorf("getent ran %d times for exists and gid, want 1: %q", len(got), got)
	}
}

// A group answered under another name (for example with a domain suffix) is
// an error naming it, as for users.
func TestGroupGetentOtherNameIsError(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"group " + nssGroup: {out: nssGroup + "@example.com:x:5002:"},
		}, 2)}
	})
	exists, err := newGroup(context.Background(), nssGroup).Exists()
	if err == nil || exists {
		t.Fatalf("Exists() = %v, %v; want an error for an answer under another name", exists, err)
	}
	if !strings.Contains(err.Error(), nssGroup+"@example.com") {
		t.Errorf("error %q does not name what getent returned", err)
	}
}
