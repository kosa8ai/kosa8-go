package kosa8

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCloudQuick(t *testing.T) {
	ctx, up, ran := context.Background(), false, []string{}
	quickPoll = time.Millisecond
	health := map[string]any{"id": "health", "kind": "quick", "command": "df"}
	_, c := newRawStub(t, func(r rawReq) rawAnswer {
		ok := func(v any) rawAnswer { return rawAnswer{status: 200, json: v} }
		switch r.Method + " " + strings.TrimPrefix(strings.SplitN(r.Path, "?", 2)[0], "/v1/sandboxes/sbx_1") {
		case "GET /v1/start":
			return ok(map[string]any{"suggest": "Make a quiz"})
		case "POST /v1/start":
			return ok(map[string]any{"kind": "agent", "needs": nil, "task": r.JSON(t)})
		case "GET ":
			return ok(map[string]any{"sandbox": map[string]any{"id": "sbx_1", "state": "running"}})
		case "GET /quick":
			return ok(map[string]any{"jobs": []any{health, map[string]any{"id": "start", "kind": "serve", "command": "serve"}}, "suggest": "Start the app"})
		case "POST /quick":
			return ok(map[string]any{"kind": "command", "drafted": true, "shown": "rm x", "says": "It can delete things.", "job": health})
		case "POST /exec":
			b := r.JSON(t)
			ran = append(ran, b["cmd"].([]any)[2].(string))
			if b["background"] == true {
				up = true
				return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "running"}})
			}
			return ok(map[string]any{"exit": 0, "stdout": "out", "stderr": ""})
		case "GET /exec/bg_1":
			return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "running"}})
		case "GET /ports":
			if up {
				return ok(map[string]any{"ports": []any{map[string]any{"port": 3000}}})
			}
			return ok(map[string]any{"ports": []any{}})
		case "POST /previews":
			return ok(map[string]any{"preview": map[string]any{"port": 3000, "url": "https://x.test/"}})
		case "POST /quick/result":
			return ok(map[string]any{"ok": true, "headline": "Yes, it is healthy"})
		}
		return rawAnswer{status: 404, json: map[string]any{"error": "not_found", "message": r.Method + " " + r.Path}}
	})
	b, err := c.Sandboxes.Get(ctx, "sbx_1")
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := b.QuickJobs(ctx)
	if err != nil || len(jobs) != 2 {
		t.Fatal(jobs, err)
	}
	if r, err := b.QuickRun(ctx, jobs[0]); err != nil || r.Headline != "Yes, it is healthy" || r.Output != "out" || *r.ExitCode != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := b.QuickRun(ctx, jobs[1]); err != nil || r.URL != "https://x.test/" {
		t.Fatalf("%+v %v", r, err)
	}
	p, err := b.QuickPlan(ctx, "delete x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.QuickRunPlan(ctx, p, false); !errors.Is(err, ErrNotConfirmed) || len(ran) != 2 {
		t.Fatalf("a drafted command ran without a yes: %v %v", err, ran)
	}
	if r, err := b.QuickRunPlan(ctx, p, true); err != nil || !r.OK {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCloudRecommend(t *testing.T) {
	ctx := context.Background()
	var asked string
	_, c := newRawStub(t, func(r rawReq) rawAnswer {
		asked = r.Method + " " + r.Path
		if r.Method == "POST" {
			return rawAnswer{status: 200, json: map[string]any{"kind": "agent", "needs": nil, "task": r.JSON(t)}}
		}
		return rawAnswer{status: 200, json: map[string]any{"suggest": "Make a quiz", "sandbox": map[string]any{"id": "sbx_1", "state": "running"}}}
	})
	if r, err := c.Recommend(ctx); err != nil || r.Suggest != "Make a quiz" || asked != "GET /v1/start" {
		t.Fatalf("%+v %v %s", r, err, asked)
	}
	if p, err := c.PlanStart(ctx, "a report", "a.csv"); err != nil || p.Task["file"] != "a.csv" || p.Needs != "" {
		t.Fatalf("%+v %v", p, err)
	}
	b := &CloudSandbox{c: c, Info: CloudSandboxInfo{ID: "sbx_1"}}
	if n, err := b.QuickNext(ctx, "table:a b"); err != nil || n != "Make a quiz" {
		t.Fatalf("%q %v", n, err)
	}
}

// The right port, a missed poll, long output, no exit code, the audit words.
func TestCloudQuickEdges(t *testing.T) {
	quickPoll = time.Millisecond
	var ran []map[string]any
	asked, said, port := 0, 0, 0.0
	_, c := newRawStub(t, func(r rawReq) rawAnswer {
		ok := func(v any) rawAnswer { return rawAnswer{status: 200, json: v} }
		path, query, _ := strings.Cut(r.Path, "?")
		switch r.Method + " " + strings.TrimPrefix(path, "/v1/sandboxes/sbx_1") {
		case "POST /exec":
			b := r.JSON(t)
			ran = append(ran, b)
			if b["background"] == true {
				return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "running"}})
			}
			return ok(map[string]any{"exit": 0, "stdout": "out"})
		case "GET /exec/bg_1":
			if asked++; asked == 1 {
				return rawAnswer{status: 404, json: map[string]any{"error": "not_found", "message": "blink"}}
			}
			if query != "" {
				return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "exited", "output": query}})
			}
			if ran[len(ran)-1]["cmd"].([]any)[2] == "serve" {
				return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "running"}})
			}
			return ok(map[string]any{"exec": map[string]any{"id": "bg_1", "state": "exited", "exit": nil, "output": nil, "output_truncated": true, "output_bytes": 2000000}})
		case "GET /ports":
			l := []any{map[string]any{"port": 5432}}
			if len(ran) > 0 {
				l = append(l, map[string]any{"port": 9000, "loopback": true}, map[string]any{"port": 8080})
			}
			return ok(map[string]any{"ports": l})
		case "POST /previews":
			port = r.JSON(t)["port"].(float64)
			return ok(map[string]any{"preview": map[string]any{"url": "https://x.test/"}})
		case "POST /quick/result":
			said++
			return rawAnswer{status: 400, json: map[string]any{"error": "bad", "message": "no"}}
		}
		return rawAnswer{status: 404, json: map[string]any{"error": "not_found", "message": r.Path}}
	})
	ctx, b := context.Background(), &CloudSandbox{c: c, Info: CloudSandboxInfo{ID: "sbx_1"}}
	if r, err := b.QuickRun(ctx, CloudQuickJob{ID: "app", Kind: "serve", Command: "serve"}); err != nil || r.URL == "" || port != 8080 {
		t.Fatalf("%+v %v port %v", r, err, port)
	}
	if r, err := b.QuickRun(ctx, CloudQuickJob{ID: "t", Kind: "long", Command: "x"}); err != nil || r.OK || r.ExitCode != nil || r.Output != "offset=1984000" || said != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	j := CloudQuickJob{ID: "words", Title: "delete x", Kind: "quick", Command: "rm x", Drafted: true}
	r, err := b.QuickRunPlan(ctx, CloudQuickPlan{Kind: "command", Drafted: true, Job: &j}, true)
	if last := ran[len(ran)-1]; err != nil || !r.OK || r.Headline != "Done" || last["drafted"] != true || last["asked"] != "delete x" {
		t.Fatalf("%+v %v %v", r, err, last)
	}
}
