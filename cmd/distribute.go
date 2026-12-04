package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/spf13/cobra"
	"github.com/sunjae0802/gh-assgn-dist/internal"
)

var distributeTemplate string
var distributeClassroom string
var distributeDryRun bool
var distributeOnly string

var DistributeCmd = &cobra.Command{
	Use:   "distribute ASSGN",
	Short: "Distribute an assignment as per-student repos",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		assgn := args[0]

		classroomFile := distributeClassroom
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

		students, unmatched := filterStudents(students, distributeOnly)
		for _, u := range unmatched {
			fmt.Printf("warning: %q from --only is not in the roster\n", u)
		}
		if len(students) == 0 {
			return fmt.Errorf("no students selected")
		}

		template := distributeTemplate
		if template == "" {
			template = c.Org + "/" + assgn
		}

		client, err := api.DefaultRESTClient()
		if err != nil {
			return err
		}

		// Verify template repo exists
		templateOwner, templateName, err := splitRepo(template)
		if err != nil {
			return err
		}
		var templateRepo struct{ FullName string `json:"full_name"` }
		if err := client.Get(fmt.Sprintf("repos/%s/%s", templateOwner, templateName), &templateRepo); err != nil {
			return fmt.Errorf("template repo %q not found: %w", template, err)
		}

		for _, student := range students {
			repoName := internal.RepoName(c.Name, assgn, student.GitHub)
			org := c.Org

			exists, err := repoExists(client, org, repoName)
			if err != nil {
				fmt.Printf("warning: failed to check if repo %s exists: %v\n", repoName, err)
				continue
			}

			// A repo that doesn't exist yet can't have invitations. If the
			// lookup fails, carry on as if nothing had expired.
			expired := false
			if exists {
				expired, err = hasExpiredInvite(client, org, repoName, student.GitHub)
				if err != nil {
					fmt.Printf("warning: failed to list invitations for %s: %v\n", repoName, err)
				}
			}

			if distributeDryRun {
				if exists {
					fmt.Printf("# %s/%s already exists, skipping creation\n", org, repoName)
				} else {
					fmt.Printf("gh api -X POST /repos/%s/%s/generate -f owner=%s -f name=%s -f private=true\n",
						templateOwner, templateName, org, repoName)
				}
				if expired {
					fmt.Println(expiredInviteWarning(student.GitHub, org, repoName))
					continue
				}
				fmt.Printf("gh api -X PUT /repos/%s/%s/collaborators/%s -f permission=write\n",
					org, repoName, student.GitHub)
				continue
			}

			if exists {
				fmt.Printf("%s already exists, skipping creation\n", repoName)
			} else {
				// Create repo from template
				body := map[string]interface{}{
					"owner":   org,
					"name":    repoName,
					"private": true,
				}
				bodyBytes, _ := json.Marshal(body)
				var createdRepo struct{ FullName string `json:"full_name"` }
				if err := client.Post(fmt.Sprintf("repos/%s/%s/generate", templateOwner, templateName), bytes.NewReader(bodyBytes), &createdRepo); err != nil {
					fmt.Printf("warning: failed to create repo %s: %v\n", repoName, err)
					continue
				}
				fmt.Printf("Created %s\n", createdRepo.FullName)
			}

			// Expired invites are only reported, so don't add the student again
			if expired {
				fmt.Println(expiredInviteWarning(student.GitHub, org, repoName))
				continue
			}

			// Add student as outside collaborator with write access (idempotent,
			// so this also repairs repos where a prior run's invite failed)
			collabBody := map[string]string{"permission": "write"}
			collabBytes, _ := json.Marshal(collabBody)
			var collabResp struct{}
			if err := client.Put(fmt.Sprintf("repos/%s/%s/collaborators/%s", org, repoName, student.GitHub), bytes.NewReader(collabBytes), &collabResp); err != nil {
				fmt.Printf("warning: failed to add collaborator %s to %s: %v\n", student.GitHub, repoName, err)
			} else {
				fmt.Printf("Added %s as collaborator on %s\n", student.GitHub, repoName)
			}
		}

		return nil
	},
}

// filterStudents keeps only the students whose GitHub username appears in the
// comma-separated only list, matching case-insensitively because GitHub
// usernames are. An empty list selects everyone. It also reports the entries of
// the list that matched no student, which usually means a typo.
func filterStudents(students []internal.Student, only string) ([]internal.Student, []string) {
	if strings.TrimSpace(only) == "" {
		return students, nil
	}

	wanted := map[string]bool{}
	var order []string
	for _, u := range strings.Split(only, ",") {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		key := strings.ToLower(u)
		if !wanted[key] {
			wanted[key] = true
			order = append(order, u)
		}
	}

	var selected []internal.Student
	matched := map[string]bool{}
	for _, s := range students {
		key := strings.ToLower(s.GitHub)
		if wanted[key] {
			selected = append(selected, s)
			matched[key] = true
		}
	}

	var unmatched []string
	for _, u := range order {
		if !matched[strings.ToLower(u)] {
			unmatched = append(unmatched, u)
		}
	}
	return selected, unmatched
}

// hasExpiredInvite reports whether org/name has an expired invitation addressed
// to username. Usernames are matched case-insensitively.
func hasExpiredInvite(client *api.RESTClient, org, name, username string) (bool, error) {
	var invites []struct {
		Expired bool
		Invitee struct{ Login string }
	}
	if err := client.Get(fmt.Sprintf("repos/%s/%s/invitations?per_page=100", org, name), &invites); err != nil {
		return false, err
	}
	for _, inv := range invites {
		if inv.Expired && strings.EqualFold(inv.Invitee.Login, username) {
			return true, nil
		}
	}
	return false, nil
}

func expiredInviteWarning(username, org, name string) string {
	return fmt.Sprintf("warning: invite for %s to %s/%s has expired", username, org, name)
}

func splitRepo(repo string) (string, string, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return "", "", fmt.Errorf("invalid repo format %q: expected owner/name", repo)
	}
	return owner, name, nil
}

// repoExists reports whether org/name already exists on GitHub.
func repoExists(client *api.RESTClient, org, name string) (bool, error) {
	var repo struct{ FullName string `json:"full_name"` }
	err := client.Get(fmt.Sprintf("repos/%s/%s", org, name), &repo)
	if err == nil {
		return true, nil
	}
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
		return false, nil
	}
	return false, err
}

func init() {
	DistributeCmd.Flags().StringVar(&distributeTemplate, "template", "", "Template repo (owner/name); defaults to ORG/ASSGN")
	DistributeCmd.Flags().StringVar(&distributeClassroom, "classroom", "", "Classroom YAML file (default \"classroom.yaml\")")
	DistributeCmd.Flags().BoolVar(&distributeDryRun, "dry-run", false, "Print gh api commands without executing")
	DistributeCmd.Flags().StringVar(&distributeOnly, "only", "", "Comma-separated GitHub usernames to distribute to (default: everyone in the roster)")
}
