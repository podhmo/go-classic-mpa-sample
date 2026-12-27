//declscope:namespace event

package web

import (
	"bufio"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// nextLine reads one SSE line off the stream with a deadline so a silent
// server fails the test instead of hanging it.
func nextLine(t *testing.T, lines <-chan string, errs <-chan error) string {
	t.Helper()
	select {
	case l := <-lines:
		return l
	case err := <-errs:
		t.Fatalf("stream error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for an SSE line")
	}
	return ""
}

func TestIssueEventsStreamsPublishedChanges(t *testing.T) {
	st := newFakeStore()
	issue := st.addIssue("live", "body", "open", time.Now())
	hub := events.NewHub()
	srv := httptest.NewServer(New(fakeDependencies(st), workspaceStoreAdapterFactory(st), WithHub(hub)))
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/w/default/issues/" + itoa(issue.ID) + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	lines := make(chan string)
	errs := make(chan error, 1)
	go func() {
		r := bufio.NewReader(resp.Body)
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				errs <- err
				return
			}
			lines <- strings.TrimRight(l, "\n")
		}
	}()

	if got := nextLine(t, lines, errs); got != "retry: 3000" {
		t.Fatalf("first frame = %q, want retry directive", got)
	}
	nextLine(t, lines, errs) // blank line ends the frame

	hub.Publish(events.Change{Topic: events.IssueTopic(issue.ID), Kind: events.KindComment, Target: 42})
	if got := nextLine(t, lines, errs); got != "id: 1" {
		t.Fatalf("id line = %q", got)
	}
	if got := nextLine(t, lines, errs); got != "event: comment" {
		t.Fatalf("event line = %q", got)
	}
	data := nextLine(t, lines, errs)
	if !strings.HasPrefix(data, "data: ") || !strings.Contains(data, `"target":42`) {
		t.Fatalf("data line = %q", data)
	}
}

func TestIssueEventsNotFound(t *testing.T) {
	st := newFakeStore()
	srv := httptest.NewServer(New(fakeDependencies(st), workspaceStoreAdapterFactory(st)))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL + "/w/default/issues/999/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestIssueCommentsFragment(t *testing.T) {
	st := newFakeStore()
	issue := st.addIssue("frag", "body", "open", time.Now())
	if _, err := st.CreateComment(t.Context(), issue.ID, "first", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateComment(t.Context(), issue.ID, "second", 0); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(fakeDependencies(st), workspaceStoreAdapterFactory(st)))
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/w/default/issues/" + itoa(issue.ID) + "/fragments/comments?ids=2")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `id="issue-meta"`) {
		t.Fatal("meta swap node missing")
	}
	if !strings.Contains(string(body), `id="comment-2"`) {
		t.Fatal("comment-2 missing")
	}
	if strings.Contains(string(body), `id="comment-1"`) {
		t.Fatal("comment-1 should be filtered out by ?ids=2")
	}

	// No ids = the resync path: the whole list must come back.
	resp2, err := srv.Client().Get(srv.URL + "/w/default/issues/" + itoa(issue.ID) + "/fragments/comments")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	body2, _ := io.ReadAll(resp2.Body)
	for _, want := range []string{`id="comment-1"`, `id="comment-2"`} {
		if !strings.Contains(string(body2), want) {
			t.Fatalf("resync fragment missing %s", want)
		}
	}

	// A present but empty ids parameter is an explicit empty selection.
	resp3, err := srv.Client().Get(srv.URL + "/w/default/issues/" + itoa(issue.ID) + "/fragments/comments?ids=")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != 200 {
		t.Fatalf("empty ids status = %d", resp3.StatusCode)
	}
	body3, _ := io.ReadAll(resp3.Body)
	if !strings.Contains(string(body3), `id="issue-meta"`) {
		t.Fatal("empty ids should still render the meta swap node")
	}
	if strings.Contains(string(body3), `id="comment-`) {
		t.Fatal("empty ids should filter every comment out")
	}
}

// Live-update discussion fragments carry the thread index as a second
// data-swap companion: appended threads change the rows, replies change
// their counts, and the article fragment is the initial/no-JS markup.
func TestDiscussionFragmentsRenderThreadIndex(t *testing.T) {
	st := newFakeStore()
	d := st.addDiscussion("live discussion", "body", 2, time.Now())
	tid, err := st.CreateDiscussionThread(t.Context(), d.ID, "## Palette lookup\n\nUse seed data.", 0)
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateDiscussionThread(t.Context(), d.ID, "another thread", 0)
	if err != nil {
		t.Fatal(err)
	}
	rid, err := st.CreateDiscussionComment(t.Context(), d.ID, tid, "first reply", 0)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(fakeDependencies(st), workspaceStoreAdapterFactory(st)))
	defer srv.Close()

	get := func(path string) string {
		t.Helper()
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s status = %d", path, resp.StatusCode)
		}
		return string(body)
	}

	base := "/w/default/discussions/" + itoa(d.ID)
	threadBody := get(base + "/fragments/threads?ids=" + itoa(tid))
	for _, want := range []string{
		`id="thread-index"`,
		`href="#thread-` + itoa(tid) + `"`,
		`href="#thread-` + itoa(other) + `"`,
		`>Palette lookup</span>`,
		`1 reply`,
		`id="thread-` + itoa(tid) + `"`,
	} {
		if !strings.Contains(threadBody, want) {
			t.Errorf("threads fragment missing %q", want)
		}
	}

	// An explicitly empty selection is the removal path's index-only
	// refresh: swap companions render, but no timeline row comes back.
	emptyBody := get(base + "/fragments/threads?ids=")
	for _, want := range []string{`id="thread-index"`, `href="#thread-` + itoa(tid) + `"`, `href="#thread-` + itoa(other) + `"`} {
		if !strings.Contains(emptyBody, want) {
			t.Errorf("empty threads fragment missing %q", want)
		}
	}
	if strings.Contains(emptyBody, `class="card comment`) {
		t.Error("empty threads fragment should not render timeline rows")
	}

	replyBody := get(base + "/fragments/replies?thread=" + itoa(tid) + "&ids=" + itoa(rid))
	for _, want := range []string{`id="thread-index"`, `1 reply`, `id="comment-` + itoa(rid) + `"`} {
		if !strings.Contains(replyBody, want) {
			t.Errorf("replies fragment missing %q", want)
		}
	}

	articleBody := get(base + "/fragments/article")
	for _, want := range []string{`id="discussion-article"`, `id="thread-index"`, `href="#thread-` + itoa(tid) + `"`} {
		if !strings.Contains(articleBody, want) {
			t.Errorf("article fragment missing %q", want)
		}
	}
}

// filterByID used to reuse items[:0]; callers that also need the
// unfiltered list (the thread index does) must not see that backing array
// rewritten by the filtered selection.
func TestFilterByIDDoesNotMutateInput(t *testing.T) {
	items := []int64{4, 5, 6}
	out := filterByID(items, map[int64]bool{6: true}, func(v int64) int64 { return v })
	if len(out) != 1 || out[0] != 6 {
		t.Fatalf("out = %v", out)
	}
	if got := fmt.Sprint(items); got != "[4 5 6]" {
		t.Fatalf("input mutated: %s", got)
	}
}
