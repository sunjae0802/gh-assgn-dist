package cmd

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

func TestRepoCommits(t *testing.T) {
	client, err := api.NewGraphQLClient(api.ClientOptions{
		Host:      "github.com",
		AuthToken: "test",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			req, _ := io.ReadAll(r.Body)
			body := ""
			switch {
			case strings.Contains(string(req), `"name":"active"`):
				body = `{"data":{"repository":{"defaultBranchRef":{"target":{
					"messageHeadline":"Fix the bug","committedDate":"2026-12-01T19:30:00Z",
					"history":{"totalCount":7}}}}}}`
			case strings.Contains(string(req), `"name":"empty"`):
				body = `{"data":{"repository":{"defaultBranchRef":null}}}`
			case strings.Contains(string(req), `"name":"broken"`):
				body = `{"data":null,"errors":[{"type":"INTERNAL","message":"boom"}]}`
			default:
				body = `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],
					"message":"Could not resolve to a Repository with the name 'org/gone'."}]}`
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    r,
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := repoCommits(client, "org", "active")
	if err != nil {
		t.Fatal(err)
	}
	wantDate := time.Date(2026, 12, 1, 19, 30, 0, 0, time.UTC)
	if got.NoRepo || got.Count != 7 || got.Headline != "Fix the bug" || !got.Date.Equal(wantDate) {
		t.Errorf("active repo = %+v", got)
	}

	got, err = repoCommits(client, "org", "empty")
	if err != nil || got.NoRepo || got.Count != 0 {
		t.Errorf("empty repo = %+v, err %v", got, err)
	}

	got, err = repoCommits(client, "org", "gone")
	if err != nil || !got.NoRepo {
		t.Errorf("missing repo = %+v, err %v", got, err)
	}

	if _, err = repoCommits(client, "org", "broken"); err == nil {
		t.Error("broken repo: expected an error")
	}
}

func TestFormatCommits(t *testing.T) {
	date := time.Date(2026, 12, 1, 19, 30, 0, 0, time.UTC)
	local := date.Local().Format("2006-01-02 15:04")

	tests := []struct {
		name string
		in   commitStatus
		want string
	}{
		{name: "no repo", in: commitStatus{NoRepo: true}, want: "no repo"},
		{name: "empty", in: commitStatus{}, want: "no commits"},
		{name: "one", in: commitStatus{Count: 1, Headline: "Initial commit", Date: date},
			want: `1 commit, latest ` + local + ` "Initial commit"`},
		{name: "many", in: commitStatus{Count: 7, Headline: "Fix the bug", Date: date},
			want: `7 commits, latest ` + local + ` "Fix the bug"`},
	}

	for _, tt := range tests {
		if got := formatCommits(tt.in); got != tt.want {
			t.Errorf("%s: formatCommits() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
