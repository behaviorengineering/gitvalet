package pullrequest

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/behaviorengineering/olly/pkg/olly"
	forge "github.com/git-pkgs/forge"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/behaviorengineering/gitvalet/pkg/forgeclient"
)

// Detail is one pull request as a listing or a read shows it.
type Detail struct {
	Number  int
	Title   string
	URL     string
	Draft   bool
	HeadSHA string
	// HeadRef is the name of the branch the pull request opened from.
	HeadRef string
	Labels  []string
}

// NewPR is a pull request to open.
type NewPR struct {
	Base, Head, Title, Body string
	Labels                  []string
}

// Status is one commit status, its state in forge's words: "success", "failure", "pending", "error", "cancelled",
// "skipped" or "unknown".
type Status struct {
	Context     string
	State       string
	Description string
}

// Checks summarises the CI runs a forge holds for one commit: GitHub workflow runs or GitLab pipelines.
type Checks struct {
	// Total is how many runs the commit has.
	Total int
	// Failed counts the finished runs that did not pass: failed, timed out, cancelled or waiting on an action.
	Failed int
	// Pending counts the runs still queued or running.
	Pending int
}

// HostConfig holds what a Host needs. Fill it, then call CreateHost.
type HostConfig struct {
	// Client MUST have a forge registered for Repo.Domain, with forge.WithForge or RegisterDomain.
	Client *forge.Client
	Repo   forgeclient.RepositoryRef
	// GitLab sends commit statuses in GitLab's words, such as "failed" for a failure. A domain that contains "gitlab"
	// gets it without this.
	GitLab bool
}

// CreateHost returns a Host for the repository. It panics when the config has no client.
func (c HostConfig) CreateHost() *Host {
	if c.Client == nil {
		panic("pullrequest: HostConfig needs a forge client")
	}
	gitlab := c.GitLab || strings.Contains(strings.ToLower(c.Repo.Domain), "gitlab")
	return &Host{client: c.Client, repo: c.Repo, gitlab: gitlab, tracer: olly.Tracer(TracerName)}
}

// Host reads and writes one repository's pull requests, commit statuses, CI runs and labels on any forge that
// git-pkgs/forge supports. Every method reaches the forge's API, so its context MUST carry a deadline; transient
// failures are retried.
type Host struct {
	client *forge.Client
	repo   forgeclient.RepositoryRef
	gitlab bool
	tracer trace.Tracer
}

// OpenPRs lists the open pull requests, oldest first.
func (h *Host) OpenPRs(ctx context.Context) ([]Detail, error) {
	prs, err := hostCall(ctx, h, "forge list open pull requests", func(fg forge.Forge) ([]forge.PullRequest, error) {
		return fg.PullRequests().List(ctx, h.repo.Owner, h.repo.Name, forge.ListPROpts{State: "open", Sort: "created", Order: "asc"})
	})
	if err != nil {
		return nil, fmt.Errorf("pullrequest: list open pull requests: %w", err)
	}
	details := make([]Detail, 0, len(prs))
	for i := range prs {
		details = append(details, detailOf(&prs[i]))
	}
	sortByNumber(details)
	return details, nil
}

// Get reads one pull request, with its last commit and its labels.
func (h *Host) Get(ctx context.Context, number int) (Detail, error) {
	pr, err := hostCall(ctx, h, "forge read pull request", func(fg forge.Forge) (*forge.PullRequest, error) {
		return fg.PullRequests().Get(ctx, h.repo.Owner, h.repo.Name, number)
	})
	if err != nil {
		return Detail{}, fmt.Errorf("pullrequest: read #%d: %w", number, err)
	}
	return detailOf(pr), nil
}

// Files lists the files a pull request changes, leaving out the ones it removes when withRemoved is false. It reads
// the pull request's diff, so a forge that cuts a very large diff short gives a short list.
func (h *Host) Files(ctx context.Context, number int, withRemoved bool) ([]string, error) {
	diff, err := hostCall(ctx, h, "forge read pull request diff", func(fg forge.Forge) (string, error) {
		return fg.PullRequests().Diff(ctx, h.repo.Owner, h.repo.Name, number)
	})
	if err != nil {
		return nil, fmt.Errorf("pullrequest: read the diff of #%d: %w", number, err)
	}
	return filesInDiff(diff, withRemoved), nil
}

// Statuses lists a commit's statuses, newest first.
func (h *Host) Statuses(ctx context.Context, commit string) ([]Status, error) {
	raw, err := hostCall(ctx, h, "forge list commit statuses", func(fg forge.Forge) ([]forge.CommitStatus, error) {
		return fg.CommitStatuses().List(ctx, h.repo.Owner, h.repo.Name, commit)
	})
	if err != nil {
		return nil, fmt.Errorf("pullrequest: list statuses of %s: %w", commit, err)
	}
	statuses := make([]Status, 0, len(raw))
	for _, s := range raw {
		statuses = append(statuses, Status{Context: s.Context, State: string(s.State), Description: s.Description})
	}
	return statuses, nil
}

// SetStatus puts a status on a commit. State is "success", "failure", "pending" or "error", and the host sends it in
// the forge's own words.
func (h *Host) SetStatus(ctx context.Context, commit string, status Status) error {
	opts := forge.SetCommitStatusOpts{State: h.nativeState(status.State), Context: status.Context, Description: status.Description}
	if _, err := hostCall(ctx, h, "forge set commit status", func(fg forge.Forge) (*forge.CommitStatus, error) {
		return fg.CommitStatuses().Set(ctx, h.repo.Owner, h.repo.Name, commit, opts)
	}); err != nil {
		return fmt.Errorf("pullrequest: set the %s status of %s: %w", status.State, commit, err)
	}
	return nil
}

// Checks summarises the CI runs on a commit that branch holds. A commit with none has a zero Total.
func (h *Host) Checks(ctx context.Context, branch, commit string) (Checks, error) {
	runs, err := hostCall(ctx, h, "forge list CI runs", func(fg forge.Forge) ([]forge.CIRun, error) {
		return fg.CI().ListRuns(ctx, h.repo.Owner, h.repo.Name, forge.ListCIRunOpts{Branch: branch})
	})
	if err != nil {
		return Checks{}, fmt.Errorf("pullrequest: list CI runs of %s: %w", branch, err)
	}
	return summarise(runs, commit), nil
}

// EnsureLabel creates a label, and does nothing when it is already there.
func (h *Host) EnsureLabel(ctx context.Context, name, color, description string) error {
	_, err := hostCall(ctx, h, "forge read label", func(fg forge.Forge) (*forge.Label, error) {
		return fg.Labels().Get(ctx, h.repo.Owner, h.repo.Name, name)
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, forge.ErrNotFound) {
		return fmt.Errorf("pullrequest: read label %q: %w", name, err)
	}
	opts := forge.CreateLabelOpts{Name: name, Color: strings.TrimPrefix(color, "#"), Description: description}
	if _, err := hostCall(ctx, h, "forge create label", func(fg forge.Forge) (*forge.Label, error) {
		return fg.Labels().Create(ctx, h.repo.Owner, h.repo.Name, opts)
	}); err != nil {
		return fmt.Errorf("pullrequest: create label %q: %w", name, err)
	}
	return nil
}

// Create opens a pull request and returns it.
func (h *Host) Create(ctx context.Context, pr NewPR) (Detail, error) {
	opts := forge.CreatePROpts{Title: pr.Title, Body: pr.Body, Head: pr.Head, Base: pr.Base, Labels: pr.Labels}
	created, err := hostCall(ctx, h, "forge create pull request", func(fg forge.Forge) (*forge.PullRequest, error) {
		return fg.PullRequests().Create(ctx, h.repo.Owner, h.repo.Name, opts)
	})
	if err != nil {
		return Detail{}, fmt.Errorf("pullrequest: open a pull request from %s: %w", pr.Head, err)
	}
	return detailOf(created), nil
}

// FileAt returns a file's text at a commit.
func (h *Host) FileAt(ctx context.Context, path, ref string) (string, error) {
	file, err := hostCall(ctx, h, "forge read file", func(fg forge.Forge) (*forge.FileContent, error) {
		return fg.Files().Get(ctx, h.repo.Owner, h.repo.Name, path, ref)
	})
	if err != nil {
		return "", fmt.Errorf("pullrequest: read %s at %s: %w", path, ref, err)
	}
	return string(file.Content), nil
}

// hostCall runs one forge call the way every Host method does: it checks the deadline first, starts a client span and
// retries transient failures. A method on Host cannot be generic, so this is a function.
func hostCall[T any](ctx context.Context, h *Host, name string, call func(fg forge.Forge) (T, error)) (out T, err error) {
	if ctx == nil {
		return out, fmt.Errorf("pullrequest: nil context: %w", ErrMissingDeadline)
	}
	if _, ok := ctx.Deadline(); !ok {
		return out, ErrMissingDeadline
	}
	ctx, span := h.tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("forge.domain", h.repo.Domain)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, name+" failed")
		}
		span.End()
	}()
	fg, err := h.client.ForgeFor(h.repo.Domain)
	if err != nil {
		return out, fmt.Errorf("pullrequest: %w", err)
	}
	return withRetry(ctx, h.repo.Domain, func() (T, error) { return call(fg) })
}

// nativeState turns a status state into the words the forge takes on write: GitLab says "failed" for a failure and
// has no "error".
func (h *Host) nativeState(state string) string {
	if h.gitlab && (state == string(forge.CommitStatusFailure) || state == string(forge.CommitStatusError)) {
		return "failed"
	}
	return state
}
