//go:build lbatest

package acceptance

import (
	"bytes"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/acceptance/m2"
	"github.com/cleotev/browser_agent/test/fakeext"
)

// These tests prove the daemon half of claim CC5 (T5, UC29) on real processes: the real
// lba host, two real lba mcp, the probe, and the fake extension. The fake sends a
// group_lost for client A, as the extension does after the person closes the group of A.
// The event comes first in the next result of A, once, and in no result of B. The stdin
// close of B gives client_gone at the extension, which is what makes it retitle the group
// (extension/test/group.test.ts). The close by the person, the batch of the extension,
// and the title are for gate step G2 (test/acceptance/m2/cc5.sh). Broken looks like
// events: [] in the next result of A, the event in a result of B, or no client_gone.

const (
	cc5NameA = "cc5-alpha"
	cc5NameB = "cc5-bravo"
)

func TestChainGroupLost(t *testing.T) {
	t.Parallel()
	b := launchChainBuild(t)
	t.Run("delivery", func(t *testing.T) {
		t.Parallel()
		cc5Delivery(t, b, true)
	})
	// The broken case of the claim, on real daemon output: the verdict must catch it.
	t.Run("no_event", func(t *testing.T) {
		t.Parallel()
		cc5Delivery(t, b, false)
	})
}

// cc5Open is a tab_open of one test page, on the host of lcURL.
func cc5Open(page string) string {
	return fmt.Sprintf(`{"call":"tab_open","args":{"url":%q}}`, strings.TrimSuffix(lcURL, "text.html")+page)
}

// cc5Delivery runs A with two tabs and B with one, and sends a group_lost for A only if
// send. A calls tab_list twice: the first is the next result after the event, and the
// second shows that it comes once. The release of the last pause of B ends its list, so
// the probe closes the stdin of lba mcp.
func cc5Delivery(t *testing.T, b launchChainTools, send bool) {
	root := lcRoot(t)
	ext := lcStartExt(t, b, root, nil)
	goA, endA, goB, endB := filepath.Join(root, "go-a"), filepath.Join(root, "end-a"), filepath.Join(root, "go-b"), filepath.Join(root, "end-b")
	listA := lcList(cc5Open("state.html"), cc5Open("hidden.html"), lcPause(goA), `{"call":"tab_list"}`, `{"call":"tab_list"}`, lcPause(endA))
	var outA bytes.Buffer
	pA := lcTeeProbe(t, b, root, listA, &outA, "--client-name", cc5NameA)
	pA.waitPause(3)
	pidA := ext.daemon(1)
	tabsA := []int{lcTabID(t, lcWantOK(t, pA.waitStep(1))), lcTabID(t, lcWantOK(t, pA.waitStep(2)))}

	pB := lcStartProbe(t, b, root, lcList(cc5Open("text.html"), lcPause(goB), `{"call":"tab_list"}`, lcPause(endB)),
		"--client-name", cc5NameB)
	pB.waitPause(2)
	pidB := ext.record(lcWait, "the hello of B", func(r fakeext.Record) bool {
		return r.Link == 1 && lcDaemonHello(r) && r.Env.Client != pidA
	}).Env.Client
	tabB := lcTabID(t, lcWantOK(t, pB.waitStep(1)))
	if slices.Contains(tabsA, tabB) {
		t.Fatalf("A has tabs %v and B has tab %d", tabsA, tabB)
	}

	wantA := tabsA
	if send {
		// The host keeps one ordered queue for each socket, so the event reaches the
		// daemon of A before any later reply, and no barrier is needed.
		ext.send(pidA, string(fakeext.GroupLost()))
		wantA = []int{}
	}
	if got := ext.Tabs(pidA); !slices.Equal(got, wantA) {
		t.Errorf("the fake has tabs %v for A, want %v", got, wantA)
	}
	if got := ext.Tabs(pidB); !slices.Equal(got, []int{tabB}) {
		t.Errorf("the fake has tabs %v for B, want only %d", got, tabB)
	}

	// B reads first, while the event of A can still wait in the queue of A.
	lcResume(t, goB)
	blockB := lcWantOK(t, pB.waitStep(3))
	if got := lcEvents(t, blockB); len(got) != 0 {
		t.Errorf("a result of B has events %v", got)
	}
	if got := lcListed(t, blockB); !slices.Equal(got, []int{tabB}) {
		t.Errorf("B lists %v, want only %d", got, tabB)
	}

	lcResume(t, goA)
	next := pA.waitStep(4)
	if next.Text == nil || !lcEventsFirst.MatchString(*next.Text) {
		t.Errorf("the next result of A does not start with events: %v", next)
	}
	block := lcWantOK(t, next)
	wantEvents := []any{}
	if send {
		ids := []any{float64(tabsA[0]), float64(tabsA[1])}
		wantEvents = []any{map[string]any{"name": proto.EventGroupLost, "tab_ids": ids}}
	}
	if got := lcEvents(t, block); !reflect.DeepEqual(got, wantEvents) {
		t.Errorf("events of the next result of A = %v, want %v", got, wantEvents)
	}
	if got := lcListed(t, block); !slices.Equal(got, wantA) {
		t.Errorf("A lists %v, want %v", got, wantA)
	}
	if got := lcEvents(t, lcWantOK(t, pA.waitStep(5))); len(got) != 0 {
		t.Errorf("the second tab_list of A has events %v, want none", got)
	}

	lcResume(t, endB)
	pB.wantCleanEnd()
	lcWantClientGone(t, ext, root, pidB)
	if lcFileGone(t, lcSock(root, pidA)) {
		t.Error("the exit of B removed the socket of A")
	}
	lcResume(t, endA)
	pA.wantCleanEnd()

	closed, reasons := m2.CC5LostReasons([]byte(listA), outA.Bytes())
	if send {
		if want := slices.Sorted(slices.Values(tabsA)); len(reasons) != 0 || !slices.Equal(closed, want) {
			t.Errorf("the CC5 verdict of A: closed %v, reasons %q, want %v and a pass", closed, reasons, want)
		}
	} else if len(reasons) != 1 || !strings.Contains(reasons[0], "events: []") {
		t.Errorf("the CC5 verdict of A gave %q, want the events: [] reason", reasons)
	}
}
