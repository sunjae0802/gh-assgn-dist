package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/spf13/cobra"
	"github.com/sunjae0802/gh-assgn-dist/internal"
)

var archiveClassroom string
var archiveDryRun bool

var ArchiveCmd = &cobra.Command{
	Use:   "archive ASSGN",
	Short: "Archive the student repos for an assignment",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		assgn := args[0]

		classroomFile := archiveClassroom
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

		client, err := api.DefaultRESTClient()
		if err != nil {
			return err
		}

		for _, student := range students {
			repoName := internal.RepoName(c.Name, assgn, student.GitHub)
			label := studentLabel(student)

			status, err := archiveRepo(client, c.Org, repoName, archiveDryRun)
			if err != nil {
				fmt.Printf("%s: failed to archive %s: %v\n", label, repoName, err)
				continue
			}
			if archiveDryRun && status == statusWouldArchive {
				fmt.Printf("gh api -X PATCH /repos/%s/%s -F archived=true\n", c.Org, repoName)
			}
			fmt.Printf("%s: %s\n", label, status)
		}

		return nil
	},
}

// What archiveRepo reports for a repo, worded as it is printed.
const (
	statusArchived        = "archived"
	statusAlreadyArchived = "already archived"
	statusNoRepo          = "no repo"
	statusWouldArchive    = "would archive"
)

// archiveRepo archives org/name unless it is missing or already archived. With
// dryRun it only looks, reporting statusWouldArchive in place of archiving.
func archiveRepo(client *api.RESTClient, org, name string, dryRun bool) (string, error) {
	path := fmt.Sprintf("repos/%s/%s", org, name)

	var repo struct{ Archived bool }
	if err := client.Get(path, &repo); err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
			return statusNoRepo, nil
		}
		return "", err
	}
	if repo.Archived {
		return statusAlreadyArchived, nil
	}
	if dryRun {
		return statusWouldArchive, nil
	}

	body, _ := json.Marshal(map[string]bool{"archived": true})
	var resp struct{}
	if err := client.Patch(path, bytes.NewReader(body), &resp); err != nil {
		return "", err
	}
	return statusArchived, nil
}

func init() {
	ArchiveCmd.Flags().StringVar(&archiveClassroom, "classroom", "", "Classroom YAML file (default \"classroom.yaml\")")
	ArchiveCmd.Flags().BoolVar(&archiveDryRun, "dry-run", false, "Report what would be archived without archiving")
}
