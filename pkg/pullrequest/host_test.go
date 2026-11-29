package pullrequest

import (
	"context"
	"errors"
	"testing"
	"time"

	forge "github.com/git-pkgs/forge"

	"github.com/behaviorengineering/gitvalet/pkg/forgeclient"
)

// fakeForge answers the calls Host makes. Services it does not override panic on a nil embedded interface, which
// fails a test that reaches one by mistake.
type fakeForge struct {
	forge.Forge
	prs      fakePRs
	statuses fakeStatuses
	ci       fakeCI
	labels   fakeLabels
	files    fakeFiles
}

func (f *fakeForge) PullRequests() forge.PullRequestService    { return &f.prs }
func (f *fakeForge) CommitStatuses() forge.CommitStatusService { return &f.statuses }
func (f *fakeForge) CI() forge.CIService                       { return &f.ci }
func (f *fakeForge) Labels() forge.LabelService                { return &f.labels }
func (f *fakeForge) Files() forge.FileService                  { return &f.files }

type fakePRs struct {
	forge.PullRequestService
	list    []forge.PullRequest
	listed  forge.ListPROpts
	got     *forge.PullRequest
	diff    string
	created forge.CreatePROpts
}

func (f *fakePRs) List(_ context.Context, _, _ string, opts forge.ListPROpts) ([]forge.PullRequest, error) {
	f.listed = opts
	return f.list, nil
}

func (f *fakePRs) Get(context.Context, string, string, int) (*forge.PullRequest, error) {
	return f.got, nil
}

func (f *fakePRs) Diff(context.Context, string, string, int) (string, error) { return f.diff, nil }

func (f *fakePRs) Create(_ context.Context, _, _ string, opts forge.CreatePROpts) (*forge.PullRequest, error) {
	f.created = opts
	return &forge.PullRequest{Number: 5, HTMLURL: "https://forge/5", Head: forge.PRBranch{Ref: opts.Head}}, nil
}

type fakeStatuses struct {
	forge.CommitStatusService
	list []forge.CommitStatus
	set  forge.SetCommitStatusOpts
}

func (f *fakeStatuses) List(context.Context, string, string, string) ([]forge.CommitStatus, error) {
	return f.list, nil
}

func (f *fakeStatuses) Set(_ context.Context, _, _, _ string, opts forge.SetCommitStatusOpts) (*forge.CommitStatus, error) {
	f.set = opts
	return &forge.CommitStatus{}, nil
}

type fakeCI struct {
	forge.CIService
	runs   []forge.CIRun
	listed forge.ListCIRunOpts
}

func (f *fakeCI) ListRuns(_ context.Context, _, _ string, opts forge.ListCIRunOpts) ([]forge.CIRun, error) {
	f.listed = opts
	return f.runs, nil
}

type fakeLabels struct {
	forge.LabelService
	have    bool
	created []forge.CreateLabelOpts
}

func (f *fakeLabels) Get(context.Context, string, string, string) (*forge.Label, error) {
	if f.have {
		return &forge.Label{}, nil
	}
	return nil, forge.ErrNotFound
}

func (f *fakeLabels) Create(_ context.Context, _, _ string, opts forge.CreateLabelOpts) (*forge.Label, error) {
	f.created = append(f.created, opts)
	return &forge.Label{}, nil
}

type fakeFiles struct{ forge.FileService }

func (fakeFiles) Get(_ context.Context, _, _, path, ref string) (*forge.FileContent, error) {
	return &forge.FileContent{Path: path, Content: []byte(path + "@" + ref)}, nil
}

func hostFor(t *testing.T, domain string, f *fakeForge) *Host {
	t.Helper()
	client := forge.NewClient(forge.WithForge(domain, f))
	return HostConfig{Client: client, Repo: forgeclient.RepositoryRef{Domain: domain, Owner: "o", Name: "r"}}.CreateHost()
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func TestHostFailsClosedWithoutADeadline(t *testing.T) {
	h := hostFor(t, "github.com", &fakeForge{})
	if _, err := h.OpenPRs(t.Context()); !errors.Is(err, ErrMissingDeadline) {
		t.Fatalf("OpenPRs without a deadline = %v, want ErrMissingDeadline", err)
	}
	if err := h.SetStatus(t.Context(), "abc", Status{State: "success"}); !errors.Is(err, ErrMissingDeadline) {
		t.Fatalf("SetStatus without a deadline = %v, want ErrMissingDeadline", err)
	}
}

func TestCreateHostPanicsWithoutAClient(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("want a panic")
		}
	}()
	HostConfig{}.CreateHost()
}

func TestOpenPRsListsOpenOnesOldestFirstWithLabels(t *testing.T) {
	f := &fakeForge{prs: fakePRs{list: []forge.PullRequest{
		{Number: 9, Title: "b", Draft: true, Head: forge.PRBranch{Ref: "nine", SHA: "s9"}},
		{Number: 3, Title: "a", HTMLURL: "u3", Labels: []forge.Label{{Name: "x"}}, Head: forge.PRBranch{Ref: "three", SHA: "s3"}},
	}}}
	prs, err := hostFor(t, "github.com", f).OpenPRs(deadline(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 2 || prs[0].Number != 3 || prs[0].HeadRef != "three" || prs[0].HeadSHA != "s3" || prs[0].Labels[0] != "x" || !prs[1].Draft {
		t.Fatalf("OpenPRs = %+v", prs)
	}
	if f.prs.listed.State != "open" {
		t.Fatalf("listed state %q, want open", f.prs.listed.State)
	}
}

func TestFilesReadsTheDiffAndLeavesOutDeletedUnlessAsked(t *testing.T) {
	diff := "diff --git a/a.go b/a.go\nindex 1..2 100644\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-x\n+y\n" +
		"diff --git a/old name.md b/old name.md\ndeleted file mode 100644\n--- a/old name.md\n+++ /dev/null\n"
	h := hostFor(t, "github.com", &fakeForge{prs: fakePRs{diff: diff}})
	kept, _ := h.Files(deadline(t), 1, false)
	all, _ := h.Files(deadline(t), 1, true)
	if len(kept) != 1 || kept[0] != "a.go" || len(all) != 2 || all[1] != "old name.md" {
		t.Fatalf("kept %v, all %v", kept, all)
	}
}

func TestStatusesCarryForgesNormalisedStates(t *testing.T) {
	f := &fakeForge{statuses: fakeStatuses{list: []forge.CommitStatus{{Context: "c", State: forge.CommitStatusFailure, Description: "red"}}}}
	got, err := hostFor(t, "github.com", f).Statuses(deadline(t), "abc")
	if err != nil || len(got) != 1 || got[0] != (Status{Context: "c", State: "failure", Description: "red"}) {
		t.Fatalf("Statuses = %+v, %v", got, err)
	}
}

func TestSetStatusSendsEachForgesWords(t *testing.T) {
	cases := []struct{ domain, state, want string }{
		{"github.com", "failure", "failure"},
		{"gitlab.com", "failure", "failed"},
		{"gitlab.com", "error", "failed"},
		{"gitlab.com", "success", "success"},
	}
	for _, c := range cases {
		f := &fakeForge{}
		if err := hostFor(t, c.domain, f).SetStatus(deadline(t), "abc", Status{Context: "ctx", State: c.state}); err != nil {
			t.Fatal(err)
		}
		if f.statuses.set.State != c.want || f.statuses.set.Context != "ctx" {
			t.Errorf("%s %s sent %+v, want state %s", c.domain, c.state, f.statuses.set, c.want)
		}
	}
}

func TestChecksCountsTheRunsOnTheCommit(t *testing.T) {
	f := &fakeForge{ci: fakeCI{runs: []forge.CIRun{
		{SHA: "abc", Status: forge.CIStatusCompleted, Conclusion: forge.CIConclusionSuccess},
		{SHA: "abc", Status: forge.CIStatusCompleted, Conclusion: forge.CIConclusionFailure},
		{SHA: "abc", Status: forge.CIStatusCompleted, Conclusion: forge.CIConclusionSkipped},
		{SHA: "abc", Status: forge.CIStatusRunning},
		{SHA: "older", Status: forge.CIStatusCompleted, Conclusion: forge.CIConclusionFailure},
	}}}
	got, err := hostFor(t, "github.com", f).Checks(deadline(t), "feat", "abc")
	if err != nil || got != (Checks{Total: 4, Failed: 1, Pending: 1}) {
		t.Fatalf("Checks = %+v, %v", got, err)
	}
	if f.ci.listed.Branch != "feat" {
		t.Fatalf("listed branch %q, want feat", f.ci.listed.Branch)
	}
}

func TestEnsureLabelCreatesOnlyAMissingLabel(t *testing.T) {
	missing := &fakeForge{}
	if err := hostFor(t, "github.com", missing).EnsureLabel(deadline(t), "ready", "#00ff00", "d"); err != nil {
		t.Fatal(err)
	}
	if got := missing.labels.created; len(got) != 1 || got[0].Name != "ready" || got[0].Color != "00ff00" {
		t.Fatalf("created %+v", got)
	}
	present := &fakeForge{labels: fakeLabels{have: true}}
	if err := hostFor(t, "github.com", present).EnsureLabel(deadline(t), "ready", "00ff00", "d"); err != nil || len(present.labels.created) != 0 {
		t.Fatalf("created %+v, err %v", present.labels.created, err)
	}
}

func TestCreateOpensAPullRequestWithItsLabels(t *testing.T) {
	f := &fakeForge{}
	pr, err := hostFor(t, "github.com", f).Create(deadline(t), NewPR{Base: "main", Head: "feat", Title: "t", Body: "b", Labels: []string{"a"}})
	if err != nil || pr.URL != "https://forge/5" || pr.HeadRef != "feat" {
		t.Fatalf("Create = %+v, %v", pr, err)
	}
	if f.prs.created.Base != "main" || f.prs.created.Head != "feat" || len(f.prs.created.Labels) != 1 {
		t.Fatalf("sent %+v", f.prs.created)
	}
}

func TestFileAtReturnsTheText(t *testing.T) {
	got, err := hostFor(t, "github.com", &fakeForge{}).FileAt(deadline(t), "changes/a.md", "abc")
	if err != nil || got != "changes/a.md@abc" {
		t.Fatalf("FileAt = %q, %v", got, err)
	}
}
