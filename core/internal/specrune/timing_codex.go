package specrune

import (
	"bufio"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var rolloutID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Codex names the directory after the local creation day, even after resume.
// UUIDv7 embeds that instant. Check adjacent days for timezone changes.
func boundRollout(id string, from int64) *os.File {
	home, err := os.UserHomeDir()
	if err != nil || !rolloutID.MatchString(id) {
		return nil
	}
	days := []int64{from}
	if len(id) == 36 && id[14] == '7' {
		if ms, err := strconv.ParseInt(id[:8]+id[9:13], 16, 64); err == nil {
			days = append(days, ms)
		}
	}
	var path string
	checked := map[string]bool{}
	for _, ms := range days {
		for offset := -1; offset <= 1; offset++ {
			day := time.UnixMilli(ms).UTC().AddDate(0, 0, offset)
			dir := home
			for _, part := range []string{".codex", "sessions", day.Format("2006"), day.Format("01"), day.Format("02")} {
				dir = filepath.Join(dir, part)
				info, err := os.Lstat(dir)
				if err != nil || !info.IsDir() {
					dir = ""
					break
				}
			}
			if dir == "" || checked[dir] {
				continue
			}
			checked[dir] = true
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				name := entry.Name()
				if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, "-"+id+".jsonl") {
					continue
				}
				candidate := filepath.Join(dir, name)
				if path != "" && path != candidate {
					return nil
				}
				path = candidate
			}
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	return f
}

// Decode only timing fields. Never materialize message text, tool inputs or outputs.
type rolloutEvent struct {
	Timestamp time.Time
	Type      string
	Payload   struct {
		Type, ID, Name, Role string
		Turn                 string `json:"turn_id"`
		Call                 string `json:"call_id"`
		Parent               string `json:"parent_thread_id"`
		Attribution          struct {
			ParentTurn string `json:"parent_turn_id"`
		} `json:"turn_attribution"`
		Item struct {
			Type, Kind string
			Agent      string `json:"agent_thread_id"`
		}
	}
}

// A child counts only when its own metadata and turn attribution corroborate
// the parent event. Bound the number of files even if a log contains a cycle.
func threadExecution(sessionID string, from, to int64, parent string, parentTurns map[string]bool, remaining *int) (runs []executionSpan, partial bool) {
	if *remaining <= 0 {
		return nil, true
	}
	*remaining--
	f := boundRollout(sessionID, from)
	if f == nil {
		return nil, true
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, true
	}
	// Bound archive latency even for multi-month threads. Verify the header
	// separately before consuming a truncated tail.
	const limit = 32 << 20
	scanner := bufio.NewScanner(io.LimitReader(f, info.Size()))
	scanner.Buffer(nil, 4<<20)
	var header rolloutEvent
	if !scanner.Scan() || json.Unmarshal(scanner.Bytes(), &header) != nil || header.Type != "session_meta" || header.Payload.ID != sessionID || (parent != "" && header.Payload.Parent != parent) {
		return nil, true
	}
	gap := info.Size() > limit
	if gap {
		scanner = bufio.NewScanner(io.NewSectionReader(f, info.Size()-limit, limit))
		scanner.Buffer(nil, 4<<20)
		scanner.Scan() // discard fragment
	}
	pendingSpawn := 0
	children := map[string]map[string]bool{}
	// Read only child sessions explicitly referenced inside this binding.
	defer func() {
		partial = partial || pendingSpawn > 0
		for _, id := range slices.Sorted(maps.Keys(children)) {
			turns := children[id]
			child, missing := threadExecution(id, from, to, sessionID, turns, remaining)
			runs = append(runs, child...)
			partial = partial || missing || len(child) == 0
		}
	}()
	var turn, waiting string
	var start, last, opened, activity int64
	var async bool
	var pieces []executionSpan
	seen := map[string]bool{}
	add := func(end int64) {
		if left, right := max(start, from), min(end, to); left < right {
			pieces = append(pieces, executionSpan{left, right})
		}
	}
	flushOpen := func() {
		if turn != "" && opened < to {
			// The archiving command may be in flight. A model action proves
			// activity only up to its own timestamp, never up to archive time.
			if waiting == "" && !async && activity > start {
				add(activity)
			}
			runs = append(runs, pieces...)
			partial = true
		}
	}
	for scanner.Scan() {
		var e rolloutEvent
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.Timestamp.IsZero() {
			flushOpen()
			gap = true
			turn = ""
			continue
		}
		// A fork may replay the parent's header and history before the first
		// attributed child turn. Never use those inherited turns as activity.
		if parent != "" && turn == "" && e.Type == "session_meta" && e.Payload.ID == parent {
			continue
		}
		if e.Type == "session_meta" && e.Payload.ID != sessionID {
			return runs, true
		}
		at := e.Timestamp.UnixMilli()
		p := e.Payload
		if at < header.Timestamp.UnixMilli() {
			// Forked logs can carry older parent events.
			continue
		}
		if gap {
			partial = partial || at >= from
			gap = false
		}
		if turn == "" && at > to && len(runs) > 0 {
			break
		}
		if e.Type == "event_msg" && p.Type == "task_started" {
			if parent != "" && !parentTurns[p.Attribution.ParentTurn] {
				if turn != "" {
					flushOpen()
					turn = ""
				}
				seen[p.Turn] = true
				continue
			}
			if seen[p.Turn] || (turn == p.Turn && at == opened) {
				continue
			}
			if at >= from {
				flushOpen()
			}
			turn, start, last, opened, activity = p.Turn, at, at, at, 0
			waiting, async, pieces = "", false, nil
			if turn == "" && at >= from && at < to {
				partial = true
			}
			continue
		}
		if turn == "" {
			if e.Type == "event_msg" && (p.Type == "task_complete" || p.Type == "turn_aborted") && !seen[p.Turn] && at >= from {
				partial = true
			}
			continue
		}
		if e.Type != "response_item" && e.Type != "event_msg" {
			continue
		}
		if at < last {
			partial = partial || (last >= from && start < to)
			turn = ""
			continue
		}
		last = at
		if e.Type == "response_item" {
			switch p.Type {
			case "function_call":
				switch p.Name {
				case "request_user_input":
					if waiting == "" {
						add(at)
						waiting = "call:" + p.Call
					}
				case "request_user_input_async":
					async = true
				case "spawn_agent", "followup_task":
					if at >= from && at < to {
						pendingSpawn++
					}
				}
			case "function_call_output":
				if p.Call != "" && waiting == "call:"+p.Call {
					start, waiting = at, ""
				}
			case "message":
				if async && p.Role == "user" {
					partial = partial || (at >= from && start < to)
					start, async = at, false
				}
			}
			// While an asynchronous question is pending, keep activity up to
			// the latest assistant action, never extend it to a later user reply.
			if waiting == "" && (p.Role == "assistant" || p.Type == "function_call" || p.Type == "custom_tool_call" || p.Type == "reasoning") {
				activity = at
				if async {
					add(at)
					start = at
				}
			}
			continue
		}
		if p.Turn != turn {
			continue
		}
		switch p.Type {
		case "item_completed":
			if at >= from && at < to && p.Item.Type == "SubAgentActivity" && (p.Item.Kind == "started" || p.Item.Kind == "interacted") {
				if pendingSpawn > 0 {
					pendingSpawn--
				}
				id := p.Item.Agent
				if children[id] == nil {
					children[id] = map[string]bool{}
				}
				children[id][turn] = true
			}
		case "turn_paused":
			if waiting == "" {
				add(at)
				waiting = "pause"
			}
		case "turn_resumed":
			if waiting == "pause" {
				start, waiting = at, ""
			}
		case "task_complete", "turn_aborted":
			if opened == at && at >= from && at <= to && waiting == "" && !async {
				pieces = append(pieces, executionSpan{at, at})
			} else if async || waiting != "" {
				partial = partial || (at >= from && start < to)
			} else {
				add(at)
			}
			runs = append(runs, pieces...)
			seen[turn] = true
			turn = ""
			if at >= to {
				return runs, partial
			}
		}
	}
	flushOpen()
	return runs, partial || gap || scanner.Err() != nil
}
