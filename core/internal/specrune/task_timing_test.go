package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTaskExecutionUnion(t *testing.T) {
	// 主会话 00–20 中途等待 10–15，子会话 05–12，恢复后 30–40。
	const m = int64(time.Minute / time.Millisecond)
	spans := []executionSpan{{30 * m, 40 * m}, {0, 10 * m}, {5 * m, 12 * m}, {15 * m, 20 * m}, {5 * m, 12 * m}, {2 * m, 4 * m}}
	if got := executionMillis(spans); got != 27*m {
		t.Fatalf("union=%d", got)
	}
}

func TestTimingTaskSwitch(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(TasksDir(root), "demo")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := initTiming(dir, now); err != nil {
		t.Fatal(err)
	}
	stamp, err := readTiming(dir)
	if err != nil {
		t.Fatal(err)
	}
	stop := now.Add(time.Minute)
	stamp.ArchivedAt = &stop
	ref := ".specrune/tasks/demo"
	const key = "codex_test"
	recordTimingEdge(root, ref, key, now.UnixMilli(), true)
	recordTimingEdge(root, ref, key, now.UnixMilli()+2000, false)
	recordTimingEdge(root, ref, key, now.UnixMilli()+3000, true)
	// 缺少当前会话指针，不得将未闭合的绑定外推至归档。
	got, partial := boundIntervals(root, ref, stamp)
	if !partial || executionMillis(got[key]) != 2000 {
		t.Fatalf("windows=%v partial=%t", got, partial)
	}
}

func TestTaskTimingZeroAndForeignFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := initTiming(dir, now); err != nil {
		t.Fatal(err)
	}
	var res ArchiveResult
	archiveTiming(root, "demo", dir, now, &res)
	if res.Timing.ElapsedMS == nil || *res.Timing.ElapsedMS != 0 || res.Timing.ActiveMS != nil {
		t.Fatalf("wrong zero: %+v", res.Timing)
	}
	raw, err := os.ReadFile(filepath.Join(dir, timingFile))
	if err != nil {
		t.Fatal(err)
	}
	var disk TaskTiming
	if err := json.Unmarshal(raw, &disk); err != nil || disk.ElapsedMS == nil || *disk.ElapsedMS != 0 || disk.ActiveMS != nil {
		t.Fatalf("bad disk summary %s", raw)
	}
	path := filepath.Join(dir, timingFile)
	if err := os.WriteFile(path, []byte("my notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if initTiming(dir, now) == nil {
		t.Fatal("overwrote foreign file")
	}
	var second ArchiveResult
	archiveTiming(root, "demo", dir, now, &second)
	if text, err := os.ReadFile(path); err != nil || string(text) != "my notes" || len(second.Warnings) == 0 {
		t.Fatalf("file=%q error=%v warnings=%v", text, err, second.Warnings)
	}
}

func TestTimingChildOnlyCountsLinkedTurns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "23")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	write := func(id string, events map[int]string) {
		t.Helper()
		raw := ""
		for i := range 11 {
			if body, ok := events[i]; ok {
				raw += "{\"timestamp\":\"" + base.Add(time.Duration(i)*time.Second).Format(time.RFC3339) + "\"," + body + "}\n"
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "rollout-2026-12-23T00-00-00-"+id+".jsonl"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("main", map[int]string{
		0: `"type":"session_meta","payload":{"id":"main"}`,
		1: `"type":"event_msg","payload":{"type":"task_started","turn_id":"p"}`,
		2: `"type":"event_msg","payload":{"type":"item_completed","turn_id":"p","item":{"type":"SubAgentActivity","kind":"started","agent_thread_id":"child"}}`,
		3: `"type":"event_msg","payload":{"type":"turn_paused","turn_id":"p"}`,
		8: `"type":"event_msg","payload":{"type":"turn_resumed","turn_id":"p"}`,
		9: `"type":"event_msg","payload":{"type":"task_complete","turn_id":"p"}`,
	})
	write("child", map[int]string{
		0: `"type":"session_meta","payload":{"id":"child","parent_thread_id":"main"}`,
		1: `"type":"session_meta","payload":{"id":"main"}`,
		2: `"type":"event_msg","payload":{"type":"task_started","turn_id":"c","turn_attribution":{"parent_turn_id":"p"}}`,
		5: `"type":"event_msg","payload":{"type":"task_complete","turn_id":"c"}`,
		6: `"type":"event_msg","payload":{"type":"task_started","turn_id":"other","turn_attribution":{"parent_turn_id":"unrelated"}}`,
		7: `"type":"event_msg","payload":{"type":"task_complete","turn_id":"other"}`,
	})
	got, partial := codexExecution("main", base.UnixMilli(), base.UnixMilli()+10000)
	if partial || executionMillis(got) != 5000 {
		t.Fatalf("unexpected linked execution: %v partial=%t", got, partial)
	}
}

func TestTimingLostBindingPersistsPartial(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(TasksDir(root), "task")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := initTiming(dir, now); err != nil {
		t.Fatal(err)
	}
	rt := filepath.Join(root, DirWorkflow, DirRuntime)
	if err := os.WriteFile(rt, []byte("obstacle"), 0600); err != nil {
		t.Fatal(err)
	}
	recordTimingEdge(root, "task", "codex_b", now.UnixMilli(), true)
	if err := os.Remove(rt); err != nil {
		t.Fatal(err)
	}
	recordTimingEdge(root, "task", "codex_a", now.UnixMilli(), true)
	recordTimingEdge(root, "task", "codex_a", now.UnixMilli()+1000, false)
	var res ArchiveResult
	archiveTiming(root, "task", dir, now.Add(time.Minute), &res)
	if !res.Timing.Partial || len(res.Warnings) == 0 {
		t.Fatalf("silent missing data: %+v", res)
	}
}
