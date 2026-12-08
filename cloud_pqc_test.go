package kosa8

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func pqcJobJSON(state string) map[string]any {
	j := map[string]any{"id": "pqc_1", "repo": "acme/api", "ref": "main", "state": state, "created_at": 1, "created_by": "key:k1",
		"endpoints": []any{"api.acme.com"}, "checks": nil, "agent": nil, "score": 80, "error": nil, "program_id": nil,
		"items":  []any{map[string]any{"key": "scan", "kind": "scan", "id": nil, "title": "Validate", "state": "done", "detail": "ok", "pr_url": nil}},
		"counts": map[string]any{"pass": 6, "warn": 2, "fail": 1, "na": 3}, "fix": []any{"go_version"},
		"gate": map[string]any{"min_score": 70, "passed": true, "reasons": []any{}}, "url": "https://app.kosa8.com/app#agent/pqc/pqc_1"}
	if state == "done" {
		j["report"] = map[string]any{"content": map[string]any{"format": "kosa8.pqc-report.v1", "score": 80}, "sha256": "abc",
			"signature": map[string]any{"alg": "Ed25519+ML-DSA-65", "signed": "kosa8-pqc-report-v1:abc",
				"ed25519": map[string]any{"public_key": "E", "sig": "e"}, "ml_dsa_65": map[string]any{"public_key": "M", "sig": "m"}, "verify": "https://api.kosa8.com/v1/pqc/verify"}}
	}
	return j
}

func pqaJSON() map[string]any {
	return map[string]any{"id": "pqa_1", "created_at": 1, "expires_at": 2, "expired": false, "created_by": "key:k1", "score": 90,
		"counts": map[string]any{"pass": 9, "warn": 0, "fail": 1, "na": 0}, "kosa8": map[string]any{"post_quantum": 5, "planned": 1, "total": 7},
		"actions": 1, "shared": true, "share_url": "https://app.kosa8.com/attest/t", "url": "https://app.kosa8.com/reports/pqa/pqa_1",
		"content": map[string]any{"format": "kosa8.pq-attestation.v1"}, "sha256": "def",
		"signature": map[string]any{"alg": "Ed25519+ML-DSA-65", "signed": "kosa8-pqc-report-v1:def", "ed25519": map[string]any{"public_key": "E", "sig": "e"}, "ml_dsa_65": map[string]any{"public_key": "M", "sig": "m"}}}
}

func TestCloudPQCCalls(t *testing.T) {
	s, c := newCloudStub(t, func(r seenReq) (int, any) {
		switch {
		case r.Path == "/v1/pqc/catalog":
			return 200, map[string]any{"checks": []any{map[string]any{"id": "go_version", "area": "Dependencies", "title": "Go 1.24+"}},
				"agents": []any{map[string]any{"id": "pq-inventory", "title": "Inventory", "says": "s", "read_only": true, "kind": "assess"}}, "statement": "Self-assessment"}
		case r.Path == "/v1/pqc/jobs" && r.Method == "POST" && r.Body["repos"] != nil:
			return 202, map[string]any{"program": map[string]any{"id": "pqp_1", "repos": 2, "state": "queued", "score": nil, "gate_passed": nil,
				"pull_requests": []any{}, "jobs": []any{pqcJobJSON("queued")}, "url": "u"}}
		case r.Path == "/v1/pqc/jobs" && r.Method == "POST":
			return 202, map[string]any{"job": pqcJobJSON("queued")}
		case r.Path == "/v1/pqc/jobs":
			return 200, map[string]any{"jobs": []any{pqcJobJSON("running")}}
		case r.Path == "/v1/pqc/jobs/pqc_1/cancel":
			return 200, map[string]any{"job": pqcJobJSON("cancelled")}
		case r.Path == "/v1/pqc/jobs/pqc_1":
			return 200, map[string]any{"job": pqcJobJSON("done")}
		case r.Path == "/v1/pqc/programs/pqp_1":
			return 200, map[string]any{"program": map[string]any{"id": "pqp_1", "repos": 2, "state": "done", "score": 75, "gate_passed": true, "jobs": []any{}},
				"report": map[string]any{"content": map[string]any{"format": "kosa8.pqc-program-report.v1"}, "sha256": "p", "signature": map[string]any{"alg": "Ed25519+ML-DSA-65"}}}
		case r.Path == "/v1/pqc/posture":
			return 200, map[string]any{"sandboxes": map[string]any{"sbx_1": map[string]any{"status": "pass"}}, "swarms": map[string]any{"s1": map[string]any{"sandboxes": 2, "status": "fail"}},
				"runs": map[string]any{}, "agents": nil, "tool_policy": nil, "attestation": map[string]any{"id": "pqa_1", "score": 90}}
		case r.Path == "/v1/pqc/attestations" && r.Method == "GET":
			return 200, map[string]any{"attestations": []any{pqaJSON()}}
		case strings.HasPrefix(r.Path, "/v1/pqc/attestations"):
			return 201, map[string]any{"attestation": pqaJSON()}
		case r.Path == "/v1/pqc/key":
			return 200, map[string]any{"alg": "Ed25519+ML-DSA-65", "ed25519": "E", "ml_dsa_65": "M", "encoding": "base64url", "signs": "kosa8-pqc-report-v1:<sha>", "both_required": true}
		case r.Path == "/v1/pqc/verify":
			return 200, map[string]any{"valid": true, "ed25519": true, "ml_dsa_65": true, "sha256": "abc", "signed": true}
		}
		return 404, map[string]any{"error": "not_found", "message": r.Path}
	})
	ctx := context.Background()

	cat, err := c.PQC.Catalog(ctx)
	if err != nil || cat.Checks[0].ID != "go_version" || !cat.Agents[0].ReadOnly || cat.Agents[0].Kind != "assess" || cat.Statement == "" {
		t.Fatalf("catalog = %+v, %v", cat, err)
	}
	j, err := c.PQC.Scan(ctx, CloudPQCScanOptions{Repo: "acme/api", Ref: "main", Endpoints: []string{"api.acme.com"}, Agents: []string{"pq-inventory"},
		Gate: &CloudPQCGate{MinScore: Ptr(70), FailOnFail: true}})
	if err != nil || j.ID != "pqc_1" || j.State != "queued" || *j.Ref != "main" || j.Counts.NA != 3 || j.Gate.MinScore == nil || *j.Gate.Passed != true || j.Done() {
		t.Fatalf("scan = %+v, %v", j, err)
	}
	b := s.last().Body
	want := map[string]any{"repo": "acme/api", "ref": "main", "endpoints": []any{"api.acme.com"}, "agents": []any{"pq-inventory"},
		"gate": map[string]any{"min_score": float64(70), "fail_on_fail": true}}
	if !reflect.DeepEqual(b, want) {
		t.Fatalf("scan body = %v", b)
	}
	if _, err := c.PQC.Scan(ctx, CloudPQCScanOptions{}); !errors.Is(err, ErrUsage) {
		t.Fatalf("no repo: %v", err)
	}
	if _, err := c.PQC.Scan(ctx, CloudPQCScanOptions{Repo: "a/b", Validate: Ptr(false)}); !errors.Is(err, ErrUsage) {
		t.Fatalf("nothing to run: %v", err)
	}
	pg, err := c.PQC.ScanRepos(ctx, []string{"acme/api", "acme/web"}, CloudPQCScanOptions{Checks: []string{"go_version"}})
	if err != nil || pg.ID != "pqp_1" || pg.Repos != 2 || len(pg.Jobs) != 1 {
		t.Fatalf("program = %+v, %v", pg, err)
	}
	if b := s.last().Body; !reflect.DeepEqual(b["repos"], []any{"acme/api", "acme/web"}) || b["repo"] != nil {
		t.Fatalf("program body = %v", b)
	}
	if js, err := c.PQC.Jobs(ctx); err != nil || len(js) != 1 || js[0].State != "running" {
		t.Fatalf("jobs = %+v, %v", js, err)
	}
	j, err = c.PQC.Job(ctx, "pqc_1")
	if err != nil || !j.Done() || j.Report == nil || j.Report.SHA256 != "abc" || j.Report.Signature.MLDSA65.Sig != "m" {
		t.Fatalf("job = %+v, %v", j, err)
	}
	if j, err := c.PQC.Cancel(ctx, "pqc_1"); err != nil || j.State != "cancelled" || s.last().Method != "POST" {
		t.Fatalf("cancel = %+v, %v", j, err)
	}
	if p, err := c.PQC.Program(ctx, "pqp_1"); err != nil || p.State != "done" || p.Report == nil || p.Report.SHA256 != "p" {
		t.Fatalf("program = %+v, %v", p, err)
	}
	if p, err := c.PQC.Posture(ctx); err != nil || p.Sandboxes["sbx_1"]["status"] != "pass" || p.Swarms["s1"]["status"] != "fail" || p.Agents != nil || p.Attestation["id"] != "pqa_1" {
		t.Fatalf("posture = %+v, %v", p, err)
	}
	a, err := c.PQC.Attest(ctx, true)
	if err != nil || a.ID != "pqa_1" || !a.Shared || a.Counts.Fail != 1 || a.Signature.Alg != "Ed25519+ML-DSA-65" || s.last().Body["share"] != true {
		t.Fatalf("attest = %+v, %v", a, err)
	}
	if _, err := c.PQC.Attest(ctx, false); err != nil || len(s.last().Body) != 0 {
		t.Fatalf("attest no share: %v %v", s.last().Body, err)
	}
	if as, err := c.PQC.Attestations(ctx); err != nil || len(as) != 1 || as[0].Score == nil || *as[0].Score != 90 {
		t.Fatalf("attestations = %+v, %v", as, err)
	}
	if _, err := c.PQC.Attestation(ctx, "pqa_1"); err != nil || s.last().Path != "/v1/pqc/attestations/pqa_1" {
		t.Fatal(err)
	}
	if _, err := c.PQC.Share(ctx, "pqa_1"); err != nil || s.last().Method != "POST" || s.last().Path != "/v1/pqc/attestations/pqa_1/share" {
		t.Fatal(err)
	}
	if _, err := c.PQC.Unshare(ctx, "pqa_1"); err != nil || s.last().Method != "DELETE" || s.last().Path != "/v1/pqc/attestations/pqa_1/share" {
		t.Fatal(err)
	}
	if k, err := c.PQC.Key(ctx); err != nil || k.MLDSA65 != "M" || !k.BothRequired {
		t.Fatalf("key = %+v, %v", k, err)
	}
	v, err := c.PQC.Verify(ctx, j.Report.Content, j.Report.Signature)
	if err != nil || !v.Valid || !v.MLDSA65 || !v.Signed {
		t.Fatalf("verify = %+v, %v", v, err)
	}
	vb := s.last().Body
	if vb["content"].(map[string]any)["format"] != "kosa8.pqc-report.v1" || vb["signature"].(map[string]any)["ml_dsa_65"].(map[string]any)["sig"] != "m" {
		t.Fatalf("verify body = %v", vb)
	}
	if _, err := c.PQC.Verify(ctx, nil, nil); !errors.Is(err, ErrUsage) {
		t.Fatalf("verify nothing: %v", err)
	}
	if _, err := c.PQC.Job(ctx, ""); !errors.Is(err, ErrUsage) {
		t.Fatalf("no id: %v", err)
	}
}

func TestCloudPQCWait(t *testing.T) {
	var mu sync.Mutex
	n := 0
	_, c := newCloudStub(t, func(r seenReq) (int, any) {
		mu.Lock()
		defer mu.Unlock()
		n++
		if n < 3 {
			return 200, map[string]any{"job": pqcJobJSON("running")}
		}
		return 200, map[string]any{"job": pqcJobJSON("done")}
	})
	ctx := context.Background()
	resetSlept()
	j, err := c.PQC.Wait(ctx, "pqc_1", time.Second, 0)
	if err != nil || j.State != "done" || n != 3 || !reflect.DeepEqual(sleeps(), []time.Duration{time.Second, time.Second}) {
		t.Fatalf("wait = %s, %v, polls %d, sleeps %v", j.State, err, n, sleeps())
	}

	_, c2 := newCloudStub(t, func(r seenReq) (int, any) { return 200, map[string]any{"job": pqcJobJSON("running")} })
	j, err = c2.PQC.Wait(ctx, "pqc_1", time.Second, time.Nanosecond)
	if !errors.Is(err, ErrTimeout) || j.State != "running" {
		t.Fatalf("timeout = %s, %v", j.State, err)
	}
}

func TestCloudPQCMarkdown(t *testing.T) {
	var accept []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = append(accept, r.Header.Get("Accept"))
		switch r.URL.Path {
		case "/v1/pqc/jobs/pqc_1/report":
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			_, _ = w.Write([]byte("# Post-quantum cryptography report: acme/api\n"))
		case "/v1/pqc/attestations/pqa_1/report":
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			_, _ = w.Write([]byte("# Attestation\n"))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"error":"no_report","message":"the report is written when the job finishes"}`))
		}
	}))
	defer srv.Close()
	c, err := NewCloud(CloudOptions{APIKey: testCloudKey, BaseURL: srv.URL, Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if md, err := c.PQC.Report(ctx, "pqc_1"); err != nil || !strings.HasPrefix(md, "# Post-quantum cryptography report") {
		t.Fatalf("report = %q, %v", md, err)
	}
	if md, err := c.PQC.AttestationReport(ctx, "pqa_1"); err != nil || md != "# Attestation\n" {
		t.Fatalf("attestation report = %q, %v", md, err)
	}
	if accept[0] != "text/markdown" {
		t.Fatalf("accept = %v", accept)
	}
	if _, err := c.PQC.Report(ctx, "pqc_2"); !errors.Is(err, ErrConflict) {
		t.Fatalf("unfinished = %v", err)
	}
}

func (s *cloudStub) last() seenReq {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[len(s.seen)-1]
}

func TestCloudPQCServicesAndCheckoutURL(t *testing.T) {
	_, c := newCloudStub(t, func(r seenReq) (int, any) {
		t.Errorf("no request expected, got %s %s", r.Method, r.Path)
		return 500, nil
	})
	svc := c.PQC.Services()
	var items []string
	for _, s := range svc {
		items = append(items, s.Item)
	}
	if want := []string{"pq_review", "pq_review_large", "pq_essentials", "pq_growth", "pq_fix_pack", "enterprise"}; !reflect.DeepEqual(items, want) {
		t.Fatalf("items %v", items)
	}
	if svc[0] != (PQService{Item: "pq_review", Name: "Readiness Review (up to 10 repositories)", Kind: "one_time"}) || svc[5].Kind != "contact" || svc[2].Kind != "monthly" {
		t.Fatalf("services %+v", svc)
	}
	svc[0].Item = "changed"
	if PQServices()[0].Item != "pq_review" {
		t.Fatal("PQServices shares its slice")
	}
	for _, tc := range []struct{ item, code, email, want string }{
		{"pq_review", "", "", "https://app.kosa8.com/pay/service/pq_review"},
		{"pq_growth", "SPRING 25", "a+b@acme.com", "https://app.kosa8.com/pay/service/pq_growth?code=SPRING%2025&email=a%2Bb%40acme.com"},
		{"pq_fix_pack", "", "x@y.io", "https://app.kosa8.com/pay/service/pq_fix_pack?email=x%40y.io"},
		{"enterprise", "X", "", "https://cal.com/kosa8/30min"},
	} {
		got, err := c.PQC.CheckoutURL(tc.item, tc.code, tc.email)
		if err != nil || got != tc.want {
			t.Errorf("CheckoutURL(%q) = %q, %v; want %q", tc.item, got, err, tc.want)
		}
	}
	for _, bad := range []string{"nope", "", "PQ_REVIEW"} {
		if _, err := PQCheckoutURL(bad, "", ""); !errors.Is(err, ErrUsage) {
			t.Errorf("PQCheckoutURL(%q) err %v, want ErrUsage", bad, err)
		}
	}
}
