// Package github reads deployments, merged pull requests and workflow runs.
// It uses the REST API directly. A missing repo or a rate limit does not fail the run.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

const defaultBase = "https://api.github.com"

// Source reads optional GitHub activity for a repo.
type Source struct{}

// New returns the GitHub source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceGitHub }

// Available is false until a repo is configured. It does not call the network.
func (s *Source) Available(_ context.Context, env *source.Env) (bool, string) {
	if env == nil || strings.TrimSpace(env.GithubRepo) == "" {
		return false, "github repo not configured"
	}
	if _, _, err := splitRepo(env.GithubRepo); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// Collect returns deploy and merge markers inside the window.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if env == nil || strings.TrimSpace(env.GithubRepo) == "" {
		return nil, nil
	}
	owner, name, err := splitRepo(env.GithubRepo)
	if err != nil {
		env.Warn("github: " + err.Error())
		return nil, nil
	}
	c := &client{
		base:  strings.TrimRight(env.GithubBase, "/"),
		token: env.GithubToken,
		http:  env.HTTP,
	}
	if c.base == "" {
		c.base = defaultBase
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: 15 * time.Second}
	}
	var out []model.Event
	images := []string(nil)
	if subj != nil {
		images = subj.Images
	}
	deploys, err := c.deployments(ctx, owner, name, w, images)
	if err != nil {
		return out, finish(env, err)
	}
	out = append(out, deploys...)
	pulls, err := c.pulls(ctx, owner, name, w)
	if err != nil {
		return out, finish(env, err)
	}
	out = append(out, pulls...)
	runs, err := c.workflows(ctx, owner, name, w, images)
	if err != nil {
		return out, finish(env, err)
	}
	out = append(out, runs...)
	return out, nil
}

func finish(env *source.Env, err error) error {
	if err == nil {
		return nil
	}
	var api *apiError
	if asAPI(err, &api) {
		env.Warn("github: " + api.msg)
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	env.Warn("github: " + err.Error())
	return nil
}

type apiError struct {
	status int
	rate   bool
	msg    string
}

func (e *apiError) Error() string { return e.msg }

func asAPI(err error, dst **apiError) bool {
	ae, ok := err.(*apiError)
	if !ok {
		return false
	}
	*dst = ae
	return true
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kubesince")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, &apiError{status: res.StatusCode, msg: "repo not found or not visible"}
	}
	if res.Header.Get("X-RateLimit-Remaining") == "0" && (res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests) {
		return nil, &apiError{status: res.StatusCode, rate: true, msg: "rate limit reached; skipping"}
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, &apiError{status: res.StatusCode, rate: true, msg: "rate limit reached; skipping"}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &apiError{status: res.StatusCode, msg: fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	return body, nil
}

type deployment struct {
	ID          int64     `json:"id"`
	SHA         string    `json:"sha"`
	Ref         string    `json:"ref"`
	Environment string    `json:"environment"`
	CreatedAt   time.Time `json:"created_at"`
}

type deploymentStatus struct {
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
}

type pull struct {
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	MergedAt *time.Time `json:"merged_at"`
	User     struct {
		Login string `json:"login"`
	} `json:"user"`
}

type workflowRuns struct {
	WorkflowRuns []workflowRun `json:"workflow_runs"`
}

type workflowRun struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	HeadSHA      string    `json:"head_sha"`
	Conclusion   string    `json:"conclusion"`
	RunStartedAt time.Time `json:"run_started_at"`
	HeadBranch   string    `json:"head_branch"`
}

func (c *client) deployments(ctx context.Context, owner, repo string, w model.Window, images []string) ([]model.Event, error) {
	body, err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/deployments?per_page=20", owner, repo))
	if err != nil {
		return nil, err
	}
	var deps []deployment
	if err := json.Unmarshal(body, &deps); err != nil {
		return nil, err
	}
	var out []model.Event
	for _, d := range deps {
		ts := d.CreatedAt
		if st, err := c.successStatus(ctx, owner, repo, d.ID); err == nil && !st.IsZero() {
			ts = st
		} else if err != nil {
			return out, err
		}
		if !w.Contains(ts) {
			continue
		}
		envName := d.Environment
		if envName == "" {
			envName = "deployment"
		}
		summary := fmt.Sprintf("deployed %s @ %s", envName, shortSHA(d.SHA))
		if d.Ref != "" {
			summary += " (" + d.Ref + ")"
		}
		rel := model.RelationCluster
		if tag := shaInImages(images, d.SHA); tag != "" {
			summary += ", matches image tag " + tag
			rel = model.RelationDependency
		}
		out = append(out, model.Event{
			Time:       ts,
			Source:     model.SourceGitHub,
			Kind:       model.KindDeploy,
			Object:     model.Ref{Kind: "GitHubDeployment", Name: fmt.Sprintf("%d", d.ID)},
			Summary:    summary,
			Headline:   summary,
			Confidence: model.ConfidenceExact,
			Relation:   rel,
			Details:    map[string]string{"sha": d.SHA, "environment": d.Environment, "ref": d.Ref},
		})
	}
	return out, nil
}

func (c *client) successStatus(ctx context.Context, owner, repo string, id int64) (time.Time, error) {
	body, err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/deployments/%d/statuses", owner, repo, id))
	if err != nil {
		return time.Time{}, err
	}
	var statuses []deploymentStatus
	if err := json.Unmarshal(body, &statuses); err != nil {
		return time.Time{}, err
	}
	var latest time.Time
	for _, st := range statuses {
		if st.State != "success" {
			continue
		}
		if st.CreatedAt.After(latest) {
			latest = st.CreatedAt
		}
	}
	return latest, nil
}

func (c *client) pulls(ctx context.Context, owner, repo string, w model.Window) ([]model.Event, error) {
	body, err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/pulls?state=closed&sort=updated&direction=desc&per_page=20", owner, repo))
	if err != nil {
		return nil, err
	}
	var pulls []pull
	if err := json.Unmarshal(body, &pulls); err != nil {
		return nil, err
	}
	var out []model.Event
	for _, p := range pulls {
		if p.MergedAt == nil || !w.Contains(*p.MergedAt) {
			continue
		}
		title := model.Truncate(oneLine(p.Title), 80)
		summary := fmt.Sprintf("merged PR #%d %s", p.Number, title)
		if p.User.Login != "" {
			summary += " by " + p.User.Login
		}
		out = append(out, model.Event{
			Time:       *p.MergedAt,
			Source:     model.SourceGitHub,
			Kind:       model.KindMerge,
			Object:     model.Ref{Kind: "PullRequest", Name: fmt.Sprintf("%d", p.Number)},
			Summary:    summary,
			Headline:   summary,
			Confidence: model.ConfidenceExact,
			Relation:   model.RelationCluster,
			Details:    map[string]string{"number": fmt.Sprintf("%d", p.Number)},
		})
	}
	return out, nil
}

func (c *client) workflows(ctx context.Context, owner, repo string, w model.Window, images []string) ([]model.Event, error) {
	body, err := c.get(ctx, fmt.Sprintf("/repos/%s/%s/actions/runs?per_page=20", owner, repo))
	if err != nil {
		return nil, err
	}
	var runs workflowRuns
	if err := json.Unmarshal(body, &runs); err != nil {
		return nil, err
	}
	var out []model.Event
	for _, run := range runs.WorkflowRuns {
		if run.Conclusion != "success" && run.Conclusion != "failure" {
			continue
		}
		if !w.Contains(run.RunStartedAt) {
			continue
		}
		summary := fmt.Sprintf("workflow %s %s", run.Name, run.Conclusion)
		if run.HeadBranch != "" {
			summary += " on " + run.HeadBranch
		}
		if run.HeadSHA != "" {
			summary += " @ " + shortSHA(run.HeadSHA)
		}
		rel := model.RelationCluster
		if tag := shaInImages(images, run.HeadSHA); tag != "" {
			summary += ", matches image tag " + tag
			rel = model.RelationDependency
		}
		out = append(out, model.Event{
			Time:       run.RunStartedAt,
			Source:     model.SourceGitHub,
			Kind:       model.KindDeploy,
			Object:     model.Ref{Kind: "WorkflowRun", Name: fmt.Sprintf("%d", run.ID)},
			Summary:    summary,
			Headline:   summary,
			Confidence: model.ConfidenceExact,
			Relation:   rel,
			Details:    map[string]string{"sha": run.HeadSHA, "conclusion": run.Conclusion},
		})
	}
	return out, nil
}

func splitRepo(s string) (string, string, error) {
	s = strings.Trim(strings.TrimSpace(s), "/")
	owner, name, ok := strings.Cut(s, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", fmt.Errorf("github repo must look like owner/name")
	}
	return owner, name, nil
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func shaInImages(images []string, sha string) string {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) < 7 {
		return ""
	}
	for _, img := range images {
		tag := strings.ToLower(imageTag(img))
		if len(tag) < 7 || !isHex(tag) {
			continue
		}
		if strings.HasPrefix(sha, tag) || strings.HasPrefix(tag, sha) {
			return tag
		}
	}
	return ""
}

func imageTag(img string) string {
	if i := strings.Index(img, "@"); i >= 0 {
		img = img[:i]
	}
	slash := strings.LastIndex(img, "/")
	rest := img
	if slash >= 0 {
		rest = img[slash+1:]
	}
	colon := strings.LastIndex(rest, ":")
	if colon < 0 {
		return ""
	}
	return rest[colon+1:]
}

func isHex(s string) bool {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
