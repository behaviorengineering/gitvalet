package pullrequest

import (
	"slices"
	"strings"

	forge "github.com/git-pkgs/forge"
)

func detailOf(pr *forge.PullRequest) Detail {
	labels := make([]string, 0, len(pr.Labels))
	for _, l := range pr.Labels {
		labels = append(labels, l.Name)
	}
	return Detail{
		Number:  pr.Number,
		Title:   pr.Title,
		URL:     pr.HTMLURL,
		Draft:   pr.Draft,
		HeadSHA: pr.Head.SHA,
		HeadRef: pr.Head.Ref,
		Labels:  labels,
	}
}

func sortByNumber(details []Detail) {
	slices.SortFunc(details, func(a, b Detail) int { return a.Number - b.Number })
}

// filesInDiff lists the new path of each file a unified git diff changes. A file the diff deletes is left out unless
// withRemoved is set.
func filesInDiff(diff string, withRemoved bool) []string {
	const (
		fileHeader = "diff --git "
		newSide    = " b/"
		deleted    = "deleted file mode"
	)
	var files []string
	var path string
	var removed bool
	flush := func() {
		if path != "" && (withRemoved || !removed) {
			files = append(files, path)
		}
		path, removed = "", false
	}
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, fileHeader):
			flush()
			if i := strings.LastIndex(line, newSide); i >= 0 {
				path = line[i+len(newSide):]
			}
		case strings.HasPrefix(line, deleted):
			removed = true
		}
	}
	flush()
	return files
}

// summarise counts the runs on a commit by outcome.
func summarise(runs []forge.CIRun, commit string) Checks {
	var sum Checks
	for _, r := range runs {
		if r.SHA != commit {
			continue
		}
		sum.Total++
		switch {
		case r.Status == forge.CIStatusQueued || r.Status == forge.CIStatusRunning:
			sum.Pending++
		case isFailure(r):
			sum.Failed++
		}
	}
	return sum
}

func isFailure(r forge.CIRun) bool {
	switch r.Conclusion {
	case forge.CIConclusionFailure, forge.CIConclusionTimedOut, forge.CIConclusionCancelled, forge.CIConclusionActionRequired:
		return true
	case forge.CIConclusionSuccess, forge.CIConclusionSkipped, forge.CIConclusionNeutral, forge.CIConclusionUnknown:
		return false
	}
	return r.Status == forge.CIStatusFailed || r.Status == forge.CIStatusCancelled
}
