package kosa8

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Quick jobs: what a cloud sandbox can do, in plain words. The jobs and the
// wording are the API's, the same as in the kosa8 web app, desktop app and CLI.

// CloudQuickJob is one job. Kind is quick (answers at once), long (runs until
// it ends) or serve (runs until a page is up).
type CloudQuickJob struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Says    string `json:"says"`
	Doing   string `json:"doing"`
	Kind    string `json:"kind"`
	Port    int    `json:"port"`
	Command string `json:"command"`
	// Drafted: kosa8 AI wrote Command. Only QuickRunPlan, told a person agreed, runs it.
	Drafted bool `json:"drafted"`
}

// CloudQuickPlan is what plain words came to: Kind is job, command, agent, or
// answer, for a question that Headline and Says answer.
// For a command, which kosa8 AI wrote, show Shown and Says to a person before
// running Job. An agent plan's Task is for the kosa8 AI agent.
type CloudQuickPlan struct {
	Kind     string         `json:"kind"`
	Headline string         `json:"headline"`
	Job      *CloudQuickJob `json:"job"`
	Drafted  bool           `json:"drafted"`
	Shown    string         `json:"shown"`
	Risk     string         `json:"risk"` // look | change | danger
	Says     string         `json:"says"`
	Task     string         `json:"task"`
}

// CloudQuickResult is how a job went. URL is set for a job that opened a
// page: a private link, good for one hour.
type CloudQuickResult struct {
	OK       bool   `json:"ok"`
	Headline string `json:"headline"`
	Detail   string `json:"detail"`
	ExitCode *int   `json:"-"`
	Output   string `json:"-"`
	URL      string `json:"-"`
}

// ErrNotConfirmed refuses a command kosa8 AI wrote that no person agreed to.
var ErrNotConfirmed = errors.New("kosa8 AI wrote this command: show it to a person, then pass confirmed")

var quickPoll = time.Second

// QuickJobs lists jobs that fit what the sandbox holds. It runs nothing and
// wakes nothing.
func (b *CloudSandbox) QuickJobs(ctx context.Context) ([]CloudQuickJob, error) {
	var r struct {
		Jobs []CloudQuickJob `json:"jobs"`
	}
	err := b.c.request(ctx, "GET", b.path("/quick"), nil, &r)
	return r.Jobs, err
}

// QuickNext is what to suggest next, in words QuickPlan takes; "" for nothing.
// after is the ID of the job that just went well, or "".
func (b *CloudSandbox) QuickNext(ctx context.Context, after string) (string, error) {
	var r struct {
		Suggest string `json:"suggest"`
	}
	p := b.path("/quick")
	if after != "" {
		p += "?after=" + url.QueryEscape(after)
	}
	err := b.c.request(ctx, "GET", p, nil, &r)
	return r.Suggest, err
}

// CloudReadyJob is something kosa8 AI can do in a new sandbox. File is none,
// optional or required; Ask is the question to ask the person, if any.
type CloudReadyJob struct {
	ID    int    `json:"id"`
	Group string `json:"group"`
	Title string `json:"title"`
	Says  string `json:"says"`
	File  string `json:"file"`
	Ask   string `json:"ask"`
}

// CloudRecommendations is what to do next, from the organization's own use.
type CloudRecommendations struct {
	Recommended []struct {
		Kind      string         `json:"kind"` // job | project | sandbox
		Title     string         `json:"title"`
		Why       string         `json:"why"`
		Job       *CloudReadyJob `json:"job"`
		Repo      string         `json:"repo"`
		SandboxID string         `json:"sandbox_id"`
	} `json:"recommended"`
	Suggest string          `json:"suggest"` // words for an empty box; PlanStart takes them
	Jobs    []CloudReadyJob `json:"jobs"`
}

// CloudStartPlan is plain words as the calls that do them. Needs is file,
// words or "": ask for it first. Create is a new sandbox's body and Task the
// AI agent's; add the sandbox's id to it as sandbox_id.
type CloudStartPlan struct {
	Kind   string         `json:"kind"` // job | agent
	Title  string         `json:"title"`
	Job    *CloudReadyJob `json:"job"`
	Needs  string         `json:"needs"`
	Create map[string]any `json:"create"`
	Task   map[string]any `json:"task"`
	Show   CloudQuickJob  `json:"show"`
}

// Recommend says what to do next, each with its reason. It starts nothing.
func (c *Cloud) Recommend(ctx context.Context) (r CloudRecommendations, err error) {
	err = c.request(ctx, "GET", "/v1/start", nil, &r)
	return r, err
}

// CloudHelper is something that works by itself. State "ask" waits for a person.
type CloudHelper struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	State      string `json:"state"`
	Says       string `json:"says"`
	At         int64  `json:"at"`
	Next       int64  `json:"next"`
	SandboxID  string `json:"sandbox_id"`
	ApprovalID string `json:"approval_id"`
}

// Helpers lists everything that works by itself (agent tasks, bots,
// schedules, evals, your own agents), those that need a person first; or
// only one sandbox's, when sandboxID is not "".
func (c *Cloud) Helpers(ctx context.Context, sandboxID string) ([]CloudHelper, error) {
	path := "/v1/helpers"
	if sandboxID != "" {
		path += "?sandbox_id=" + url.QueryEscape(sandboxID)
	}
	var r struct {
		Helpers []CloudHelper `json:"helpers"`
	}
	err := c.request(ctx, "GET", path, nil, &r)
	return r.Helpers, err
}

// PlanStart turns plain words, and the name of a file they are about or "",
// into the calls that do them. It starts nothing.
func (c *Cloud) PlanStart(ctx context.Context, say, file string) (p CloudStartPlan, err error) {
	body := map[string]any{"say": say}
	if file != "" {
		body["file"] = file
	}
	err = c.request(ctx, "POST", "/v1/start", body, &p)
	return p, err
}

// QuickPlan turns plain words into a proposal. It runs nothing.
func (b *CloudSandbox) QuickPlan(ctx context.Context, say string) (CloudQuickPlan, error) {
	var p CloudQuickPlan
	err := b.c.request(ctx, "POST", b.path("/quick"), map[string]any{"say": say}, &p)
	return p, err
}

// QuickRunPlan runs a plan's job. A drafted command needs confirmed: a person
// has seen it and said yes.
func (b *CloudSandbox) QuickRunPlan(ctx context.Context, p CloudQuickPlan, confirmed bool) (CloudQuickResult, error) {
	if p.Kind == "answer" {
		return CloudQuickResult{}, fmt.Errorf("this is an answer, not a job: %s", p.Says)
	}
	if p.Job == nil {
		return CloudQuickResult{}, errors.New("this is a task for the kosa8 AI agent, not a job: start it in the kosa8 app, or with kosa8 cloud do")
	}
	if (p.Drafted || p.Job.Drafted) && !confirmed {
		return CloudQuickResult{}, fmt.Errorf("%w: %s (%s)", ErrNotConfirmed, p.Shown, p.Says)
	}
	j := *p.Job
	j.Drafted = p.Drafted || j.Drafted
	return b.quickRun(ctx, j) // a person said yes
}

// quickLimit bounds a wait whose ctx has no deadline of its own.
const quickLimit = 10 * time.Minute

// QuickRun does a job from QuickJobs and says how it went. ctx bounds the
// wait; without a deadline it is ten minutes. ExitCode is nil when the
// sandbox gave none.
func (b *CloudSandbox) QuickRun(ctx context.Context, j CloudQuickJob) (CloudQuickResult, error) {
	if j.Drafted {
		return CloudQuickResult{}, fmt.Errorf("%w: %s", ErrNotConfirmed, j.Command)
	}
	return b.quickRun(ctx, j)
}

func (b *CloudSandbox) quickRun(ctx context.Context, j CloudQuickJob) (CloudQuickResult, error) {
	if _, ok := ctx.Deadline(); !ok {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, quickLimit)
		defer stop()
	}
	serve, had := j.Kind == "serve", map[int]bool{}
	known := true
	if serve {
		ports, err := b.Ports(ctx)
		known = err == nil // not every host can list them
		for _, p := range ports {
			if !p.Loopback {
				had[p.Port] = true
			}
		}
		if had[j.Port] {
			return b.quickReady(ctx, j.Port)
		}
	}
	body := map[string]any{"cmd": []string{"sh", "-c", j.Command}}
	if j.Drafted { // for the audit log
		body["drafted"], body["asked"] = true, j.Title
	}
	var r struct {
		Exit   *int                `json:"exit"`
		Stdout string              `json:"stdout"`
		Stderr string              `json:"stderr"`
		Exec   CloudBackgroundExec `json:"exec"`
	}
	if j.Kind != "quick" {
		body["background"] = true
	}
	if err := b.c.request(ctx, "POST", b.path("/exec"), body, &r); err != nil {
		return CloudQuickResult{}, err
	}
	if j.Kind == "quick" {
		return b.quickSaid(ctx, j, r.Exit, r.Stdout+r.Stderr), nil
	}
	id, misses, local := r.Exec.ID, 0, false
	for {
		x, err := b.BackgroundExec(ctx, id)
		if err != nil && ctx.Err() == nil { // the command goes on without us
			if misses++; misses >= 5 {
				return CloudQuickResult{}, fmt.Errorf("%s: can not tell how %s is doing: %w", j.Title, id, err)
			}
		} else if err == nil {
			misses = 0
			if x.Done() {
				return b.quickSaid(ctx, j, x.ExitCode, b.quickOutput(ctx, x)), nil
			}
		}
		if serve {
			ports, _ := b.Ports(ctx)
			up := 0
			local = false
			for _, p := range ports {
				switch {
				case j.Port != 0 && p.Port != j.Port:
				case p.Loopback: // no preview reaches it
					local = true
				case j.Port != 0 || (known && !had[p.Port] && (up == 0 || p.Port < up)):
					up = p.Port
				}
			}
			if up != 0 {
				return b.quickReady(ctx, up)
			}
		}
		select {
		case <-ctx.Done():
			why := ""
			if local {
				why = "; its server listens on 127.0.0.1 only, so start it on 0.0.0.0"
			}
			return CloudQuickResult{}, fmt.Errorf("%s: still going, as %s%s: %w", j.Title, id, why, ctx.Err())
		case <-time.After(quickPoll):
		}
	}
}

func (b *CloudSandbox) quickReady(ctx context.Context, port int) (CloudQuickResult, error) {
	p, err := b.Previews().Create(ctx, port, &CloudPreviewOptions{ExpiresInS: 3600})
	if err != nil {
		return CloudQuickResult{}, err
	}
	return CloudQuickResult{OK: true, Headline: "It is ready", Detail: "Only people you give the link to can open it. The link works for one hour.", URL: p.URL}, nil
}

// quickOutput is what a command printed; past 1 MiB, its end.
func (b *CloudSandbox) quickOutput(ctx context.Context, x CloudBackgroundExec) string {
	if x.Output != nil {
		return *x.Output
	}
	if !x.OutputTruncated {
		return ""
	}
	at := int64(0)
	if x.OutputBytes != nil && *x.OutputBytes > 16000 {
		at = *x.OutputBytes - 16000
	}
	var r struct {
		Exec CloudBackgroundExec `json:"exec"`
	}
	if err := b.c.request(ctx, "GET", b.path(fmt.Sprintf("/exec/%s?offset=%d", url.PathEscape(x.ID), at)), nil, &r); err != nil || r.Exec.Output == nil {
		return "(the output is long: read it in the sandbox, under /workspace/.kosa8-bg)"
	}
	return *r.Exec.Output
}

// quickSaid words a command that has run: a failure to word it must not look
// like one of the command, so it falls back to plain words.
func (b *CloudSandbox) quickSaid(ctx context.Context, j CloudQuickJob, exit *int, out string) CloudQuickResult {
	r := CloudQuickResult{Headline: "It stopped without an answer", Detail: "Try again."}
	if exit != nil {
		part := out
		if len(part) > 8000 {
			part = strings.ToValidUTF8(part[:4000], "") + "\n" + strings.ToValidUTF8(part[len(part)-4000:], "")
		}
		var said CloudQuickResult
		if err := b.c.request(ctx, "POST", b.path("/quick/result"), map[string]any{"job": j.ID, "exit": *exit, "output": part}, &said); err == nil {
			r = said
		} else if *exit == 0 {
			r = CloudQuickResult{OK: true, Headline: "Done"}
		} else {
			r = CloudQuickResult{Headline: "That did not work"}
		}
	}
	r.ExitCode, r.Output = exit, out
	return r
}
