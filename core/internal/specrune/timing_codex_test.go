package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCodexExecution(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "23")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "rollout-2026-12-23T23-59-59-s1.jsonl")
	base := time.Date(2026, 12, 23, 23, 59, 59, 0, time.UTC).UnixMilli()
	event := func(ms int, kind string) string {
		return fmt.Sprintf("{\"timestamp\":%q,\"type\":\"event_msg\",\"payload\":{\"type\":%q,\"turn_id\":\"t\"}}\n", time.UnixMilli(base+int64(ms)).UTC().Format(time.RFC3339Nano), kind)
	}
	response := func(ms int, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":%s}`+"\n", time.UnixMilli(base+int64(ms)).UTC().Format(time.RFC3339Nano), payload)
	}
	syncCall := response(500, `{"type":"function_call","name":"request_user_input","call_id":"c"}`)
	asyncCall := strings.Replace(syncCall, "user_input", "user_input_async", 1)
	output := response(600, `{"type":"function_call_output","call_id":"c"}`)
	assistant := response(800, `{"type":"message","role":"assistant"}`)
	user := response(1400, `{"type":"message","role":"user"}`)
	meta := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"s1\"}}\n"
	start := event(0, "task_started")
	end := event(2000, "task_complete")
	pause := event(500, "turn_paused") + event(1100, "turn_resumed")
	full := []executionSpan{{base + 100, base + 1800}}
	for _, tc := range []struct {
		name, log string
		want      []executionSpan
		partial   bool
	}{
		{"zero", meta + event(200, "task_started") + event(200, "task_complete"), []executionSpan{{base + 200, base + 200}}, false},
		{"sync", meta + start + syncCall + output + end, []executionSpan{{base + 100, base + 500}, {base + 600, base + 1800}}, false},
		{"async", meta + start + asyncCall + output + assistant + user + end, []executionSpan{{base + 100, base + 500}, {base + 500, base + 800}, {base + 1400, base + 1800}}, true},
		{"outsideGap", meta + "{\n" + start + end + "{", full, false},
		{"pausedThenDamaged", meta + start + event(500, "turn_paused") + "{\n" + strings.ReplaceAll(event(1000, "task_started")+event(1200, "task_complete"), `"t"`, `"next"`), []executionSpan{{base + 100, base + 500}, {base + 1000, base + 1200}}, true},
		{"pausedThenTruncated", meta + start + event(500, "turn_paused") + "{", []executionSpan{{base + 100, base + 500}}, true},
		{"insideGap", meta + start + "{\n" + end, nil, true},
		{"crossDay", meta + start + end, full, false},
		{"abort", meta + start + pause + event(2000, "turn_aborted"), []executionSpan{{base + 100, base + 500}, {base + 1100, base + 1800}}, false},
		{"commandInFlight", meta + start + response(800, `{"type":"custom_tool_call","name":"exec"}`), []executionSpan{{base + 100, base + 800}}, true},
		{"missingEndThenNext", meta + start + event(500, "turn_paused") + strings.ReplaceAll(event(1000, "task_started")+event(1200, "task_complete"), `"t"`, `"next"`), []executionSpan{{base + 100, base + 500}, {base + 1000, base + 1200}}, true},
		{"waiting", meta + start + syncCall + user, []executionSpan{{base + 100, base + 500}}, true},
		{"asyncWaiting", meta + start + asyncCall + output + assistant, []executionSpan{{base + 100, base + 500}, {base + 500, base + 800}}, true},
		{"open", meta + start, nil, true},
		{"mismatch", strings.Replace(meta, "s1", "s2", 1) + start + end, nil, true},
		{"truncated", meta + start + "{", nil, true},
		{"replay", meta + start + end + start + end, full, false},
		{"missingStart", meta + end, nil, true},
		{"regression", meta + start + pause + event(900, "task_complete"), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(tc.log), 0600); err != nil {
				t.Fatal(err)
			}
			got, partial := codexExecution("s1", base+100, base+1800)
			if !slices.Equal(got, tc.want) || partial != tc.partial {
				t.Fatalf("got %v partial=%v", got, partial)
			}
		})
	}

	if f := boundRollout("../s1", base); f != nil {
		_ = f.Close()
		t.Fatal("accepted traversal")
	}
	if err := os.Rename(file, filepath.Join(home, "external")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "external"), file); err != nil {
		t.Skip(err)
	}
	if f := boundRollout("s1", base); f != nil {
		_ = f.Close()
		t.Fatal("followed rollout symlink")
	}
}

func codexExecution(sessionID string, from, to int64) (runs []executionSpan, partial bool) {
	remaining := 64
	return threadExecution(sessionID, from, to, "", nil, &remaining)
}
