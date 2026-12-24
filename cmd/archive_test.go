package cmd

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
)

func TestArchiveRepo(t *testing.T) {
	var patched []string
	client, err := api.NewRESTClient(api.ClientOptions{
		Host:      "github.com",
		AuthToken: "test",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			status, body := http.StatusOK, ""
			switch {
			case r.Method == http.MethodPatch:
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), `"archived":true`) {
					t.Errorf("PATCH body = %s, want archived:true", b)
				}
				patched = append(patched, r.URL.Path)
				body = `{"archived":true}`
			case r.URL.Path == "/repos/org/open":
				body = `{"archived":false}`
			case r.URL.Path == "/repos/org/done":
				body = `{"archived":true}`
			case r.URL.Path == "/repos/org/broken":
				status, body = http.StatusInternalServerError, `{"message":"boom"}`
			default:
				status, body = http.StatusNotFound, `{"message":"Not Found"}`
			}
			return &http.Response{
				StatusCode: status,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    r,
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		repo        string
		dryRun      bool
		want        string
		wantErr     bool
		wantPatches int
	}{
		{name: "archives", repo: "open", want: statusArchived, wantPatches: 1},
		{name: "already archived", repo: "done", want: statusAlreadyArchived},
		{name: "missing", repo: "gone", want: statusNoRepo},
		{name: "dry run", repo: "open", dryRun: true, want: statusWouldArchive},
		{name: "dry run on archived", repo: "done", dryRun: true, want: statusAlreadyArchived},
		{name: "api error", repo: "broken", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patched = nil
			got, err := archiveRepo(client, "org", tt.repo, tt.dryRun)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("status = %q, want %q", got, tt.want)
			}
			if len(patched) != tt.wantPatches {
				t.Errorf("PATCH calls = %v, want %d", patched, tt.wantPatches)
			}
		})
	}
}
