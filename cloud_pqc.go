package kosa8

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// Post-quantum cryptography (Cloud.PQC). A job scans a GitHub repository of
// the org's connected GitHub in a fresh sandbox (static checks, no AI), probes
// the live TLS endpoints given (did the server negotiate hybrid
// X25519MLKEM768?), runs the chosen pq-* AI agents (a read-only answer or a
// draft pull request each) and writes a report signed with Ed25519 and
// ML-DSA-65 (FIPS 204). An attestation records what kosa8 observed for the
// whole org: settings, sandboxes, agent keys, the latest scan.
//
// Reports and attestations are self-assessments with evidence, not
// certifications: no body certifies an application as post-quantum. For
// expert help with a migration see https://kosa8.com/post-quantum-migration.

// CloudPQCCheck is one validation check a job can run.
type CloudPQCCheck struct {
	ID    string `json:"id"`
	Area  string `json:"area"`
	Title string `json:"title"`
}

// CloudPQCAgent is one pq-* AI agent a job can run.
type CloudPQCAgent struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Says     string `json:"says"`
	ReadOnly bool   `json:"read_only"`
	Kind     string `json:"kind"` // assess, migrate, document
}

// CloudPQCCatalog is GET /v1/pqc/catalog: the checks and agents a job can
// run, and the statement every report carries.
type CloudPQCCatalog struct {
	Checks    []CloudPQCCheck `json:"checks"`
	Agents    []CloudPQCAgent `json:"agents"`
	Statement string          `json:"statement"`
}

// CloudPQCGate makes a job pass or fail for CI: a minimum score (0-100),
// no check in fail, and/or named checks that must pass.
type CloudPQCGate struct {
	MinScore   *int     `json:"min_score,omitempty"`
	FailOnFail bool     `json:"fail_on_fail,omitempty"`
	Require    []string `json:"require,omitempty"`
}

// CloudPQCJobGate is a job's gate and how it came out (Passed is nil until
// the job finishes).
type CloudPQCJobGate struct {
	MinScore   *int     `json:"min_score,omitempty"`
	FailOnFail bool     `json:"fail_on_fail,omitempty"`
	Require    []string `json:"require,omitempty"`
	Passed     *bool    `json:"passed"`
	Reasons    []string `json:"reasons"`
}

// CloudPQCCounts is how many checks came out pass, warn, fail and not
// applicable.
type CloudPQCCounts struct {
	Pass int `json:"pass"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
	NA   int `json:"na"`
}

// CloudPQCJobItem is one step of a job: the scan, or one agent.
type CloudPQCJobItem struct {
	Key     string  `json:"key"`
	Kind    string  `json:"kind"` // scan, agent
	ID      *string `json:"id"`
	Title   string  `json:"title"`
	State   string  `json:"state"` // pending, running, done, failed, skipped, cancelled
	Detail  *string `json:"detail"`
	Phase   *string `json:"phase"`
	Since   *int64  `json:"since"`
	PRURL   *string `json:"pr_url"`
	TaskID  *string `json:"task_id"`
	Summary *string `json:"summary,omitempty"` // Job only
}

// CloudPQCSignedKey is one of a report's two signatures.
type CloudPQCSignedKey struct {
	PublicKey string `json:"public_key"` // base64url
	Sig       string `json:"sig"`        // base64url
}

// CloudPQCSignature signs "kosa8-pqc-report-v1:<sha256 of the canonical
// JSON content>" twice; both must verify.
type CloudPQCSignature struct {
	Alg     string            `json:"alg"` // Ed25519+ML-DSA-65
	Signed  string            `json:"signed"`
	Ed25519 CloudPQCSignedKey `json:"ed25519"`
	MLDSA65 CloudPQCSignedKey `json:"ml_dsa_65"`
	Verify  string            `json:"verify,omitempty"` // the URL that checks it
}

// CloudPQCReport is a signed report: its content as kosa8 wrote it, the
// SHA-256 of its canonical JSON and the signatures. Pass Content and
// Signature to Verify unchanged.
type CloudPQCReport struct {
	Content   Info               `json:"content"`
	SHA256    string             `json:"sha256"`
	Signature *CloudPQCSignature `json:"signature"`
}

// CloudPQCJob is one post-quantum job. Times are ms since the epoch. Report
// comes with Job once the job is done.
type CloudPQCJob struct {
	ID         string            `json:"id"`
	Repo       string            `json:"repo"`
	Ref        *string           `json:"ref"`
	State      string            `json:"state"` // queued, running, done, failed, cancelled
	CreatedAt  int64             `json:"created_at"`
	FinishedAt *int64            `json:"finished_at"`
	UpdatedAt  *int64            `json:"updated_at"`
	CreatedBy  string            `json:"created_by"`
	Endpoints  []string          `json:"endpoints"`
	Checks     []string          `json:"checks"` // nil: every check
	Agent      *string           `json:"agent"`
	Items      []CloudPQCJobItem `json:"items"`
	Score      *int              `json:"score"`
	Error      *string           `json:"error"`
	ProgramID  *string           `json:"program_id"`
	Counts     *CloudPQCCounts   `json:"counts"`
	Fix        []string          `json:"fix"` // checks in fail or warn
	Gate       *CloudPQCJobGate  `json:"gate"`
	URL        string            `json:"url"`
	Report     *CloudPQCReport   `json:"report,omitempty"`
}

// Done reports whether the job has finished (done, failed or cancelled).
func (j CloudPQCJob) Done() bool {
	return j.State == "done" || j.State == "failed" || j.State == "cancelled"
}

// CloudPQCProgram is a whole-platform run: one job per repository. Report
// (signed like a job's) comes with Program once every job is done.
type CloudPQCProgram struct {
	ID           string          `json:"id"`
	Repos        int             `json:"repos"`
	State        string          `json:"state"` // queued, running, done
	Score        *int            `json:"score"`
	GatePassed   *bool           `json:"gate_passed"`
	PullRequests []string        `json:"pull_requests"`
	Jobs         []CloudPQCJob   `json:"jobs"`
	URL          string          `json:"url"`
	Report       *CloudPQCReport `json:"-"`
}

// CloudPQCScanOptions start a job. Repo is owner/name (or a github.com URL)
// of a repository the org's GitHub connection reaches.
type CloudPQCScanOptions struct {
	Repo      string
	Ref       string        // a branch, tag or commit; "" is the default branch
	Endpoints []string      // host or host:port names to probe, e.g. "api.example.com"
	Checks    []string      // check ids (Catalog); nil runs every check
	Agents    []string      // pq-* agent ids (Catalog)
	Agent     string        // the AI agent that runs them (GET /v1/agent/templates); "" is the default
	Validate  *bool         // nil or true runs the scan; Ptr(false) runs only Agents
	Gate      *CloudPQCGate // pass or fail for CI
}

// CloudPQCAttestation is one attestation. Content, SHA256 and Signature
// come with Attest and Attestation; Attestations leaves them out.
type CloudPQCAttestation struct {
	ID        string             `json:"id"`
	CreatedAt int64              `json:"created_at"`
	ExpiresAt int64              `json:"expires_at"`
	Expired   bool               `json:"expired"`
	CreatedBy *string            `json:"created_by"`
	Score     *int               `json:"score"`
	Counts    *CloudPQCCounts    `json:"counts"`
	Kosa8     Info               `json:"kosa8"` // kosa8's own side: post_quantum, planned, total
	Actions   int                `json:"actions"`
	Shared    bool               `json:"shared"`
	ShareURL  *string            `json:"share_url"`
	URL       string             `json:"url"`
	Content   Info               `json:"content,omitempty"`
	SHA256    string             `json:"sha256,omitempty"`
	Signature *CloudPQCSignature `json:"signature,omitempty"`
}

// CloudPQCPosture is GET /v1/pqc/posture: each running or sleeping
// sandbox's post-quantum status by id, grouped by swarm and RL run, each
// agent key (nil without audit:read) and the latest attestation.
type CloudPQCPosture struct {
	Sandboxes   map[string]Info `json:"sandboxes"`
	Swarms      map[string]Info `json:"swarms"` // by swarm label: sandboxes, limited, brokered, status
	Runs        map[string]Info `json:"runs"`   // by kosa8.run label, the same
	Agents      []Info          `json:"agents"`
	ToolPolicy  Info            `json:"tool_policy"`
	Attestation Info            `json:"attestation"`
}

// CloudPQCKey is GET /v1/pqc/key: kosa8's public keys, to check a report
// offline.
type CloudPQCKey struct {
	Alg          string `json:"alg"`
	Ed25519      string `json:"ed25519"`
	MLDSA65      string `json:"ml_dsa_65"`
	Encoding     string `json:"encoding"`
	Signs        string `json:"signs"`
	BothRequired bool   `json:"both_required"`
}

// CloudPQCVerification is POST /v1/pqc/verify: Valid only when both
// signatures verify against kosa8's keys and the content's hash.
type CloudPQCVerification struct {
	Valid   bool   `json:"valid"`
	Ed25519 bool   `json:"ed25519"`
	MLDSA65 bool   `json:"ml_dsa_65"`
	SHA256  string `json:"sha256"`
	Signed  bool   `json:"signed"`
}

// CloudPQC is post-quantum cryptography: scans, reports, attestations.
type CloudPQC struct{ c *Cloud }

// Catalog is the checks and agents a job can run.
func (p *CloudPQC) Catalog(ctx context.Context) (CloudPQCCatalog, error) {
	var r CloudPQCCatalog
	err := p.c.request(ctx, "GET", "/v1/pqc/catalog", nil, &r)
	return r, err
}

func pqcJobBody(o CloudPQCScanOptions) map[string]any {
	body := map[string]any{}
	if o.Ref != "" {
		body["ref"] = o.Ref
	}
	if o.Endpoints != nil {
		body["endpoints"] = o.Endpoints
	}
	if o.Checks != nil {
		body["checks"] = o.Checks
	}
	if o.Agents != nil {
		body["agents"] = o.Agents
	}
	if o.Agent != "" {
		body["agent"] = o.Agent
	}
	if o.Validate != nil {
		body["validate"] = *o.Validate
	}
	if o.Gate != nil {
		body["gate"] = o.Gate
	}
	return body
}

// Scan starts a job on one repository: the scan and live TLS probe, then
// the agents, then the signed report. It answers at once; Wait for the end.
func (p *CloudPQC) Scan(ctx context.Context, o CloudPQCScanOptions) (CloudPQCJob, error) {
	if o.Repo == "" {
		return CloudPQCJob{}, usage("Scan needs a Repo (owner/name)")
	}
	if o.Validate != nil && !*o.Validate && len(o.Agents) == 0 {
		return CloudPQCJob{}, usage("Scan needs the scan (Validate) or at least one agent")
	}
	body := pqcJobBody(o)
	body["repo"] = o.Repo
	var r struct {
		Job CloudPQCJob `json:"job"`
	}
	err := p.c.request(ctx, "POST", "/v1/pqc/jobs", body, &r)
	return r.Job, err
}

// ScanRepos starts one job per repository as one program (each on its
// default branch; o.Repo and o.Ref must be empty) with a combined report.
func (p *CloudPQC) ScanRepos(ctx context.Context, repos []string, o CloudPQCScanOptions) (CloudPQCProgram, error) {
	if len(repos) == 0 {
		return CloudPQCProgram{}, usage("ScanRepos needs at least one repository")
	}
	if o.Repo != "" || o.Ref != "" {
		return CloudPQCProgram{}, usage("ScanRepos takes repos, not Repo or Ref")
	}
	body := pqcJobBody(o)
	body["repos"] = repos
	var r struct {
		Program CloudPQCProgram `json:"program"`
		Job     *CloudPQCJob    `json:"job"`
	}
	if err := p.c.request(ctx, "POST", "/v1/pqc/jobs", body, &r); err != nil {
		return CloudPQCProgram{}, err
	}
	if r.Program.ID == "" && r.Job != nil { // one distinct repository is a plain job
		return CloudPQCProgram{Repos: 1, State: r.Job.State, Score: r.Job.Score, Jobs: []CloudPQCJob{*r.Job}, URL: r.Job.URL}, nil
	}
	return r.Program, nil
}

// Jobs is the org's 30 most recent jobs, newest first.
func (p *CloudPQC) Jobs(ctx context.Context) ([]CloudPQCJob, error) {
	var r struct {
		Jobs []CloudPQCJob `json:"jobs"`
	}
	if err := p.c.request(ctx, "GET", "/v1/pqc/jobs", nil, &r); err != nil {
		return nil, err
	}
	if r.Jobs == nil {
		r.Jobs = []CloudPQCJob{}
	}
	return r.Jobs, nil
}

func (p *CloudPQC) job(ctx context.Context, method, path string, body any) (CloudPQCJob, error) {
	var r struct {
		Job CloudPQCJob `json:"job"`
	}
	err := p.c.request(ctx, method, path, body, &r)
	return r.Job, err
}

// Job is one job, with each item's summary and, once done, its signed report.
func (p *CloudPQC) Job(ctx context.Context, id string) (CloudPQCJob, error) {
	if err := needID("Job", id); err != nil {
		return CloudPQCJob{}, err
	}
	return p.job(ctx, "GET", "/v1/pqc/jobs/"+esc(id), nil)
}

// Cancel stops a job (ErrConflict when it has already finished).
func (p *CloudPQC) Cancel(ctx context.Context, id string) (CloudPQCJob, error) {
	if err := needID("Cancel", id); err != nil {
		return CloudPQCJob{}, err
	}
	return p.job(ctx, "POST", "/v1/pqc/jobs/"+esc(id)+"/cancel", map[string]any{})
}

// Wait polls a job every interval (0 means 5 s) until it is done, failed or
// cancelled. timeout 0 waits as long as ctx allows; past it Wait returns the
// last job seen and an ErrTimeout error. The job keeps running either way.
func (p *CloudPQC) Wait(ctx context.Context, id string, interval, timeout time.Duration) (CloudPQCJob, error) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		j, err := p.Job(ctx, id)
		if err != nil || j.Done() {
			return j, err
		}
		wait := interval
		if !deadline.IsZero() {
			left := time.Until(deadline)
			if left <= 0 {
				return j, &Error{Kind: KindTimeout, Message: "post-quantum job " + id + " is still " + j.State + " after " + timeout.String()}
			}
			if left < wait {
				wait = left
			}
		}
		if err := sleepCtx(ctx, wait); err != nil {
			return j, err
		}
	}
}

// Report is a finished job's signed report as Markdown (ErrConflict until
// the job finishes).
func (p *CloudPQC) Report(ctx context.Context, id string) (string, error) {
	if err := needID("Report", id); err != nil {
		return "", err
	}
	b, err := p.c.do(ctx, "GET", "/v1/pqc/jobs/"+esc(id)+"/report", "", nil, "text/markdown")
	return string(b), err
}

// Program is a whole-platform run; once every job is done it has the
// combined signed report.
func (p *CloudPQC) Program(ctx context.Context, id string) (CloudPQCProgram, error) {
	if err := needID("Program", id); err != nil {
		return CloudPQCProgram{}, err
	}
	var r struct {
		Program CloudPQCProgram `json:"program"`
		Report  *CloudPQCReport `json:"report"`
	}
	err := p.c.request(ctx, "GET", "/v1/pqc/programs/"+esc(id), nil, &r)
	r.Program.Report = r.Report
	return r.Program, err
}

// Posture is each running or sleeping sandbox's post-quantum status, each
// agent key and the latest attestation.
func (p *CloudPQC) Posture(ctx context.Context) (CloudPQCPosture, error) {
	var r CloudPQCPosture
	err := p.c.request(ctx, "GET", "/v1/pqc/posture", nil, &r)
	return r, err
}

func (p *CloudPQC) attestation(ctx context.Context, method, path string, body any) (CloudPQCAttestation, error) {
	var r struct {
		Attestation CloudPQCAttestation `json:"attestation"`
	}
	err := p.c.request(ctx, method, path, body, &r)
	return r.Attestation, err
}

// Attest makes and signs a new attestation of the org (valid 30 days).
// share true (an admin key) also makes a public link.
func (p *CloudPQC) Attest(ctx context.Context, share bool) (CloudPQCAttestation, error) {
	body := map[string]any{}
	if share {
		body["share"] = true
	}
	return p.attestation(ctx, "POST", "/v1/pqc/attestations", body)
}

// Attestations is the org's attestations, newest first.
func (p *CloudPQC) Attestations(ctx context.Context) ([]CloudPQCAttestation, error) {
	var r struct {
		Attestations []CloudPQCAttestation `json:"attestations"`
	}
	if err := p.c.request(ctx, "GET", "/v1/pqc/attestations", nil, &r); err != nil {
		return nil, err
	}
	if r.Attestations == nil {
		r.Attestations = []CloudPQCAttestation{}
	}
	return r.Attestations, nil
}

// Attestation is one attestation with its signed content.
func (p *CloudPQC) Attestation(ctx context.Context, id string) (CloudPQCAttestation, error) {
	if err := needID("Attestation", id); err != nil {
		return CloudPQCAttestation{}, err
	}
	return p.attestation(ctx, "GET", "/v1/pqc/attestations/"+esc(id), nil)
}

// AttestationReport is one attestation as Markdown.
func (p *CloudPQC) AttestationReport(ctx context.Context, id string) (string, error) {
	if err := needID("AttestationReport", id); err != nil {
		return "", err
	}
	b, err := p.c.do(ctx, "GET", "/v1/pqc/attestations/"+esc(id)+"/report", "", nil, "text/markdown")
	return string(b), err
}

// Share makes a public link to an attestation until it expires (admin).
func (p *CloudPQC) Share(ctx context.Context, id string) (CloudPQCAttestation, error) {
	if err := needID("Share", id); err != nil {
		return CloudPQCAttestation{}, err
	}
	return p.attestation(ctx, "POST", "/v1/pqc/attestations/"+esc(id)+"/share", map[string]any{})
}

// Unshare removes an attestation's public link (admin).
func (p *CloudPQC) Unshare(ctx context.Context, id string) (CloudPQCAttestation, error) {
	if err := needID("Unshare", id); err != nil {
		return CloudPQCAttestation{}, err
	}
	return p.attestation(ctx, "DELETE", "/v1/pqc/attestations/"+esc(id)+"/share", nil)
}

// Key is kosa8's public keys for checking a report offline.
func (p *CloudPQC) Key(ctx context.Context) (CloudPQCKey, error) {
	var r CloudPQCKey
	err := p.c.request(ctx, "GET", "/v1/pqc/key", nil, &r)
	return r, err
}

// Verify checks a report's two signatures (a job's, a program's or an
// attestation's content and signature, unchanged).
func (p *CloudPQC) Verify(ctx context.Context, content Info, signature *CloudPQCSignature) (CloudPQCVerification, error) {
	var r CloudPQCVerification
	if content == nil || signature == nil {
		return r, usage("Verify needs the report's content and signature")
	}
	err := p.c.request(ctx, "POST", "/v1/pqc/verify", map[string]any{"content": content, "signature": signature}, &r)
	return r, err
}

// PQCheckoutBase is where a post-quantum service is paid for: PQCheckoutBase + item.
const PQCheckoutBase = "https://app.kosa8.com/pay/service/"

// PQEnterpriseURL is where the Enterprise service starts: a call with kosa8's people.
const PQEnterpriseURL = "https://cal.com/kosa8/30min"

// PQService is one of kosa8's post-quantum services. Kind is one_time,
// monthly or contact. Prices are at https://kosa8.com/pricing/#pq-services.
type PQService struct {
	Item string `json:"item"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

var pqServices = [...]PQService{
	{Item: "pq_review", Name: "Readiness Review (up to 10 repositories)", Kind: "one_time"},
	{Item: "pq_review_large", Name: "Readiness Review (up to 50 repositories)", Kind: "one_time"},
	{Item: "pq_essentials", Name: "Essentials retainer", Kind: "monthly"},
	{Item: "pq_growth", Name: "Growth retainer (3-month minimum)", Kind: "monthly"},
	{Item: "pq_fix_pack", Name: "5 extra fix pull requests", Kind: "one_time"},
	{Item: "enterprise", Name: "Enterprise", Kind: "contact"},
}

// PQServices lists kosa8's post-quantum services, a fresh slice each call.
// No prices here; they are at https://kosa8.com/pricing/#pq-services.
func PQServices() []PQService {
	out := make([]PQService, len(pqServices))
	copy(out, pqServices[:])
	return out
}

// PQCheckoutURL answers the page that pays for one post-quantum service,
// with no network call: PQCheckoutBase + item, with code (a discount or
// referral code) and email as URL-encoded query parameters when not empty.
// "enterprise" answers PQEnterpriseURL. An item not in PQServices is a
// KindUsage error (errors.Is(err, ErrUsage)).
func PQCheckoutURL(item, code, email string) (string, error) {
	known := false
	names := make([]string, 0, len(pqServices))
	for _, s := range pqServices {
		names = append(names, s.Item)
		known = known || s.Item == item
	}
	if !known {
		return "", usage("unknown post-quantum service %q; it is one of %s", item, strings.Join(names, ", "))
	}
	if item == "enterprise" {
		return PQEnterpriseURL, nil
	}
	esc := func(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "+", "%20") }
	var q []string
	if code != "" {
		q = append(q, "code="+esc(code))
	}
	if email != "" {
		q = append(q, "email="+esc(email))
	}
	u := PQCheckoutBase + item
	if len(q) > 0 {
		u += "?" + strings.Join(q, "&")
	}
	return u, nil
}

// Services lists kosa8's post-quantum services (no network); see PQServices.
func (p *CloudPQC) Services() []PQService { return PQServices() }

// CheckoutURL answers the page that pays for one service (no network); see PQCheckoutURL.
func (p *CloudPQC) CheckoutURL(item, code, email string) (string, error) {
	return PQCheckoutURL(item, code, email)
}
