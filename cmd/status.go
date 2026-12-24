package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/spf13/cobra"
	"github.com/sunjae0802/gh-assgn-dist/internal"
)

var statusClassroom string

var StatusCmd = &cobra.Command{
	Use:   "status ASSGN",
	Short: "Show commit counts and the latest commit for each student's repo",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		assgn := args[0]

		classroomFile := statusClassroom
		if classroomFile == "" {
			classroomFile = internal.DefaultClassroomFile
		}

		c, err := internal.LoadClassroom(classroomFile)
		if err != nil {
			return err
		}

		students, rosterWarnings, err := internal.LoadRoster(c.Roster)
		if err != nil {
			return err
		}
		for _, w := range rosterWarnings {
			fmt.Printf("warning: %s\n", w)
		}

		client, err := api.DefaultGraphQLClient()
		if err != nil {
			return err
		}

		for _, student := range students {
			repoName := internal.RepoName(c.Name, assgn, student.GitHub)

			// One block per student: their name and username, then the details
			// indented beneath it, then a blank line
			fmt.Printf("%s:\n", studentLabel(student))
			s, err := repoCommits(client, c.Org, repoName)
			if err != nil {
				fmt.Printf("    failed to read %s: %v\n\n", repoName, err)
				continue
			}
			fmt.Printf("    %s\n\n", formatCommits(s))
		}

		return nil
	},
}

// commitStatus is what status reports about one repo's default branch.
type commitStatus struct {
	NoRepo   bool
	Count    int
	Headline string
	Date     time.Time
}

const commitsQuery = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    defaultBranchRef {
      target {
        ... on Commit {
          messageHeadline
          committedDate
          history { totalCount }
        }
      }
    }
  }
}`

// repoCommits reads the commit count and latest commit on org/name's default
// branch. A repo that doesn't exist is reported through NoRepo, not an error,
// and an empty repo comes back with a zero Count.
//
// The count includes any commits copied from the template repo.
func repoCommits(client *api.GraphQLClient, org, name string) (commitStatus, error) {
	var resp struct {
		Repository struct {
			DefaultBranchRef *struct {
				Target struct {
					MessageHeadline string
					CommittedDate   time.Time
					History         struct{ TotalCount int }
				}
			}
		}
	}
	vars := map[string]interface{}{"owner": org, "name": name}
	if err := client.Do(commitsQuery, vars, &resp); err != nil {
		var gqlErr *api.GraphQLError
		if errors.As(err, &gqlErr) {
			for _, item := range gqlErr.Errors {
				if item.Type == "NOT_FOUND" {
					return commitStatus{NoRepo: true}, nil
				}
			}
		}
		return commitStatus{}, err
	}

	ref := resp.Repository.DefaultBranchRef
	if ref == nil {
		return commitStatus{}, nil
	}
	return commitStatus{
		Count:    ref.Target.History.TotalCount,
		Headline: ref.Target.MessageHeadline,
		Date:     ref.Target.CommittedDate,
	}, nil
}

// formatCommits renders a commitStatus as the detail line of a student's
// block, with the date in the local time zone.
func formatCommits(s commitStatus) string {
	switch {
	case s.NoRepo:
		return "no repo"
	case s.Count == 0:
		return "no commits"
	}

	noun := "commits"
	if s.Count == 1 {
		noun = "commit"
	}
	return fmt.Sprintf("%d %s, %s %s", s.Count, noun,
		s.Date.Local().Format("2006-01-02 15:04"), s.Headline)
}

func init() {
	StatusCmd.Flags().StringVar(&statusClassroom, "classroom", "", "Classroom YAML file (default \"classroom.yaml\")")
}
