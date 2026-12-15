package hobot

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
)

func TestTreeSavesReplayWhenAttemptFinishes(t *testing.T) {
	dir := replayTestDirectory(t)
	view := discoveryui.New(func() {}, false)
	tree := &discoveryTree{view: view}
	defer tree.replays.close()
	o := replayFixtureOperation("http://127.0.0.1/pear")
	item := discoveryAttempt{Method: "plain", Route: "proxy:private-route", Outcome: "success", SourceStatus: 200, Operation: &o, Command: "curl safe"}
	tree.observe(discoveryAttemptStarted{item: item})
	tree.observe(discoveryAttemptFinished{item: item})
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("matching attempt has no immediate replay: files=%v error=%v", files, err)
	}
}

func TestDiscoverAcceptsActualHeadlessHeaders(t *testing.T) {
	run := diagnosticRun{capture: func(context.Context, string) (map[string]string, error) {
		return map[string]string{"User-Agent": "Mozilla/5.0 HeadlessChrome/150"}, nil
	}}
	headers, reason := run.prepareHeaders(t.Context(), "http://127.0.0.1/pear", requestDefaults{TimeoutMS: int(time.Second / time.Millisecond)})
	if reason != "" || headers["User-Agent"] != "Mozilla/5.0 HeadlessChrome/150" {
		t.Fatalf("actual headless identity rejected or modified: headers=%v reason=%s", headers, reason)
	}
}

func prepareDiscoveryReplay(report discoveryReport) []string {
	r := &discoveryReplays{}
	defer r.close()
	for i, item := range report.Attempts {
		r.add(i+1, item)
	}
	var out bytes.Buffer
	_ = r.write(&out, false)
	return strings.Split(out.String(), "\n")
}

func TestTreeReplaySnapshotKeepsIdentity(t *testing.T) {
	dir := replayTestDirectory(t)
	tree := &discoveryTree{view: discoveryui.New(func() {}, false)}
	defer tree.replays.close()
	o := replayFixtureOperation("http://127.0.0.1/pear")
	miss := discoveryAttempt{Method: "plain", Outcome: "content_mismatch", SourceStatus: 200}
	tree.observe(discoveryAttemptStarted{item: miss})
	tree.observe(discoveryAttemptFinished{item: miss})
	match := discoveryAttempt{Method: "tls_fingerprint", Route: "proxy:hidden", Outcome: "success", SourceStatus: 200, Operation: &o, Command: "curl safe"}
	tree.observe(discoveryAttemptStarted{item: match})
	tree.observe(discoveryAttemptFinished{item: match})
	command := tree.model.Attempts[1].Command
	if !strings.HasPrefix(command, "hobot fetch --replay ") {
		t.Fatal(command)
	}
	for range 3 {
		tree.publish()
	}
	var out bytes.Buffer
	if err := tree.replays.write(&out, false); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("duplicate replay: files=%v error=%v", files, err)
	}
	if !strings.Contains(out.String(), command+"  #   2  tls_fingerprint") || strings.Contains(out.String(), "hidden") {
		t.Fatal(out.String())
	}
}

func TestTreeShowsReplayStorageFailureImmediately(t *testing.T) {
	dir := replayTestDirectory(t)
	if err := os.WriteFile(dir, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	tree := &discoveryTree{view: discoveryui.New(func() {}, false)}
	defer tree.replays.close()
	o := replayFixtureOperation("http://127.0.0.1/pear")
	item := discoveryAttempt{Method: "plain", Outcome: "success", SourceStatus: 200, Operation: &o, Command: "curl safe"}
	for range 2 {
		tree.observe(discoveryAttemptStarted{item: item})
		tree.observe(discoveryAttemptFinished{item: item})
	}
	if !strings.HasPrefix(tree.model.Attempts[0].Notice, "Replay unavailable:") || tree.model.Attempts[0].Command != "" {
		t.Fatalf("missing immediate warning: %+v", tree.model.Attempts[0])
	}
	if tree.model.Attempts[1].Notice != "" {
		t.Fatal("duplicate storage warning")
	}
}
