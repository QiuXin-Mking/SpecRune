package specrune

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const timingFile = "task-timing.json"

// TaskTiming 与 task.json 分开保存。nil 表示无证据，零表示实测零毫秒。
// 只保存摘要，不把运行时的会话标识或对话材料带入 Git。
type TaskTiming struct {
	Instance   string     `json:"instance"`
	CreatedAt  time.Time  `json:"createdAt,omitzero"`
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	ElapsedMS  *int64     `json:"elapsedMs"`
	ActiveMS   *int64     `json:"activeMs"`
	Partial    bool       `json:"partial"`
	Reason     string     `json:"reason,omitempty"`
}

func readTiming(dir string) (TaskTiming, error) {
	var t TaskTiming
	path := filepath.Join(dir, timingFile)
	info, err := os.Lstat(path)
	if err != nil {
		return t, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return t, errors.New("计时文件不是有效的普通文件")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !json.Valid(raw) {
		return t, errors.New("无效的计时 JSON")
	}
	if err = decoder.Decode(&t); err != nil {
		return t, err
	}
	// 仅更新本工具生成的起点文件，保留同名自定义文件。
	if len(t.Instance) != 26 || strings.ContainsAny(t.Instance, "./\\") || t.CreatedAt.IsZero() || t.ArchivedAt != nil {
		return t, errors.New("无法识别计时起点")
	}
	if t.ElapsedMS != nil || t.ActiveMS != nil || t.Reason != "" {
		return t, errors.New("计时文件已被修改")
	}
	return t, nil
}

func initTiming(dir string, now time.Time) error {
	if _, err := readTiming(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return saveTiming(dir, TaskTiming{Instance: rand.Text(), CreatedAt: now.UTC()})
}

func saveTiming(dir string, t TaskTiming) error {
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, timingFile), append(raw, '\n'), 0o644)
}

type executionSpan struct{ start, end int64 }

// 各路先剔除等待，再取并集。同一时刻无论有几个 Agent，只计一次。
func executionMillis(spans []executionSpan) int64 {
	slices.SortFunc(spans, func(a, b executionSpan) int { return cmp.Compare(a.start, b.start) })
	var total int64
	var end int64
	for i, s := range spans {
		if i == 0 || end < s.start {
			end = s.start
		}
		if s.end > end {
			total += s.end - end
			end = s.end
		}
	}
	return total
}

type timingEdge struct {
	Context string `json:"context"`
	At      int64  `json:"at"`
	Bound   bool   `json:"bound"`
}

func journalName(t TaskTiming) string {
	return filepath.Join(DirWorkflow, DirRuntime, "task-timing", t.Instance+".jsonl")
}

// 只在绑定真正变化时记录。每条边用一次追加写入，避免不同会话互相覆盖。
// 归档前可能已取消、切换任务或改名，不能仅靠归档瞬间的当前指针还原历史。
func recordTimingEdge(repoRoot, ref, key string, at int64, bound bool) {
	if ref == "" {
		return
	}
	dir, err := ResolveTaskRef(ref, repoRoot)
	if err != nil {
		return
	}
	t, err := readTiming(dir)
	if err != nil {
		return
	}
	if err := appendTimingEdge(repoRoot, t, timingEdge{Context: key, At: at, Bound: bound}); err != nil {
		// Preserve coverage loss even if a later binding can write again.
		t.Partial = true
		_ = saveTiming(dir, t)
	}
}

func appendTimingEdge(repoRoot string, t TaskTiming, edge timingEdge) error {
	root, err := os.OpenRoot(repoRoot)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := journalName(t)
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	if st, err := root.Lstat(name); err == nil && !st.Mode().IsRegular() {
		return errors.New("绑定日志不是普通文件")
	}
	f, err := root.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(edge)
	return errors.Join(err, f.Close())
}

func boundIntervals(repoRoot, ref string, t TaskTiming) (map[string][]executionSpan, bool) {
	root, err := os.OpenRoot(repoRoot)
	if err != nil {
		return nil, true
	}
	defer func() { _ = root.Close() }()
	name := journalName(t)
	if st, err := root.Lstat(name); err != nil || !st.Mode().IsRegular() || st.Size() > 4<<20 {
		return nil, true
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, true
	}
	defer func() { _ = f.Close() }()
	start, stop := t.CreatedAt.UnixMilli(), t.ArchivedAt.UnixMilli()
	windows := map[string][]executionSpan{}
	active := map[string]int64{}
	partial := t.Partial
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var e timingEdge
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.At < start || e.At > stop || !strings.HasPrefix(e.Context, "codex_") || SanitizeKey(e.Context) != e.Context {
			partial = true
			continue
		}
		first, ok := active[e.Context]
		if e.Bound {
			if ok {
				partial = true
			}
			active[e.Context] = e.At
		} else {
			delete(active, e.Context)
			if !ok || e.At < first {
				partial = true
				continue
			}
			windows[e.Context] = append(windows[e.Context], executionSpan{first, e.At})
		}
	}
	for key, first := range active {
		ctx := readSessionRaw(SessionPath(repoRoot, key))
		if NormalizeTaskRef(stringValue(ctx[keyCurrentTask])) != ref {
			partial = true
			continue
		}
		windows[key] = append(windows[key], executionSpan{first, stop})
	}
	return windows, partial || scanner.Err() != nil
}

func archiveTiming(repoRoot, ref, dest string, now time.Time, res *ArchiveResult) {
	t, err := readTiming(dest)
	if err != nil {
		res.Timing.Reason = "缺少有效的创建时间"
		if errors.Is(err, os.ErrNotExist) {
			stop := now.UTC()
			res.Timing.ArchivedAt = &stop
			if saveErr := saveTiming(dest, res.Timing); saveErr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("旧任务计时摘要保存失败：%v", saveErr))
			}
		}
		if !errors.Is(err, os.ErrNotExist) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("跳过任务计时：%v", err))
		}
		return
	}
	stop := now.UTC()
	t.ArchivedAt = &stop
	if t.Partial {
		res.Warnings = append(res.Warnings, "计时绑定记录写入失败，执行耗时可能不完整")
	}
	if stop.Before(t.CreatedAt) {
		t.Reason = "归档时间早于创建时间"
	} else {
		ms := stop.UnixMilli() - t.CreatedAt.UnixMilli()
		t.ElapsedMS = &ms
		windows, partial := boundIntervals(repoRoot, ref, t)
		var all []executionSpan
		remaining := 64
		for _, key := range slices.Sorted(maps.Keys(windows)) {
			ranges := windows[key]
			for _, r := range ranges {
				runs, missing := threadExecution(strings.TrimPrefix(key, "codex_"), r.start, r.end, "", nil, &remaining)
				partial = partial || missing
				for _, s := range runs {
					lo, hi := max(s.start, r.start), min(s.end, r.end)
					if hi > lo || (hi == lo && s.start == s.end) {
						all = append(all, executionSpan{lo, hi})
					}
				}
			}
		}
		if len(all) > 0 {
			v := executionMillis(all)
			t.ActiveMS = &v
			t.Partial = partial
			if partial {
				t.Reason = "执行记录不完整，仅统计已确认区间"
			}
		} else {
			t.Reason = "无可核实的 Agent 执行区间"
		}
	}
	res.Timing = t
	if err := saveTiming(dest, t); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("归档成功，耗时记录保存失败：%v", err))
	}
}
