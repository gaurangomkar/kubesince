package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestCollectLinksImageAndAuth(t *testing.T) {
	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		switch {
		case strings.HasSuffix(r.URL.Path, "/deployments"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"id":7,"sha":"abc1234def999999","ref":"main","environment":"production","created_at":"2026-12-05T02:10:00Z"},
				{"id":1,"sha":"0000000","ref":"main","environment":"production","created_at":"2026-12-01T00:00:00Z"}
			]`))
		case strings.Contains(r.URL.Path, "/deployments/7/statuses"):
			_, _ = w.Write([]byte(`[{"state":"success","created_at":"2026-12-05T02:11:00Z"}]`))
		case strings.Contains(r.URL.Path, "/deployments/1/statuses"):
			_, _ = w.Write([]byte(`[]`))
		case strings.HasSuffix(r.URL.Path, "/pulls"):
			_, _ = w.Write([]byte(`[
				{"number":42,"title":"fix payments url","merged_at":"2026-12-05T01:40:00Z","user":{"login":"ada"}},
				{"number":41,"title":"closed","merged_at":null,"user":{"login":"ada"}}
			]`))
		case strings.Contains(r.URL.Path, "/actions/runs"):
			_, _ = w.Write([]byte(`{"workflow_runs":[
				{"id":9,"name":"deploy","head_sha":"abc1234def999999","conclusion":"success","run_started_at":"2026-12-05T02:11:30Z","head_branch":"main"},
				{"id":8,"name":"lint","head_sha":"fff","conclusion":"skipped","run_started_at":"2026-12-05T02:00:00Z","head_branch":"main"}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	env := &source.Env{
		GithubRepo:  "acme/shop",
		GithubToken: "test-token",
		GithubBase:  srv.URL,
		HTTP:        srv.Client(),
	}
	subj := &subject.Subject{Images: []string{"ghcr.io/acme/shop/app:abc1234def"}}
	ev, err := New().Collect(context.Background(), env, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if sawAuth != "Bearer test-token" {
		t.Fatalf("auth header %q", sawAuth)
	}
	if len(env.Warnings()) != 0 {
		t.Fatalf("warnings %v", env.Warnings())
	}
	var deploy, merge, flow int
	for _, e := range ev {
		switch {
		case strings.HasPrefix(e.Summary, "deployed production"):
			deploy++
			if !strings.Contains(e.Summary, "matches image tag abc1234def") {
				t.Fatalf("deploy not linked: %s", e.Summary)
			}
			if !e.Time.Equal(time.Date(2026, 12, 5, 2, 11, 0, 0, time.UTC)) {
				t.Fatalf("deploy time %s", e.Time)
			}
			if e.Relation != model.RelationDependency {
				t.Fatalf("relation %s", e.Relation)
			}
		case strings.HasPrefix(e.Summary, "merged PR #42"):
			merge++
			if !strings.Contains(e.Summary, "by ada") {
				t.Fatalf("merge %s", e.Summary)
			}
		case strings.HasPrefix(e.Summary, "workflow deploy"):
			flow++
		default:
			t.Fatalf("unexpected %s", e.Summary)
		}
	}
	if deploy != 1 || merge != 1 || flow != 1 {
		t.Fatalf("deploy %d merge %d flow %d", deploy, merge, flow)
	}
}

func TestNotFoundAndRateLimit(t *testing.T) {
	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer notFound.Close()
	env := &source.Env{GithubRepo: "acme/missing", GithubBase: notFound.URL, HTTP: notFound.Client()}
	ev, err := New().Collect(context.Background(), env, nil, model.NewWindow(time.Now(), time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 0 {
		t.Fatalf("events %#v", ev)
	}
	if len(env.Warnings()) != 1 || !strings.Contains(env.Warnings()[0], "not found") {
		t.Fatalf("warnings %v", env.Warnings())
	}

	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
	}))
	defer limited.Close()
	env = &source.Env{GithubRepo: "acme/shop", GithubBase: limited.URL, HTTP: limited.Client()}
	ev, err = New().Collect(context.Background(), env, nil, model.NewWindow(time.Now(), time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 0 {
		t.Fatalf("events %#v", ev)
	}
	if len(env.Warnings()) != 1 || !strings.Contains(env.Warnings()[0], "rate limit") {
		t.Fatalf("warnings %v", env.Warnings())
	}
}

func TestAvailable(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || !strings.Contains(why, "not configured") {
		t.Fatalf("ok %v why %q", ok, why)
	}
	ok, why = New().Available(context.Background(), &source.Env{GithubRepo: "acme/shop"})
	if !ok || why != "" {
		t.Fatalf("ok %v why %q", ok, why)
	}
	ok, why = New().Available(context.Background(), &source.Env{GithubRepo: "nope"})
	if ok || !strings.Contains(why, "owner/name") {
		t.Fatalf("ok %v why %q", ok, why)
	}
}
