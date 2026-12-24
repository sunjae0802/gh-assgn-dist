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

		// The template must live in the classroom's org, so a stray --template
		// can't hand out another class's assignment
		templateOwner, templateName, err := splitRepo(template)
		if err != nil {
			return err
		}
		if !strings.EqualFold(templateOwner, c.Org) {
			return fmt.Errorf("template repo %q is not in the classroom's org %q", template, c.Org)
		}

		client, err := api.DefaultRESTClient()
		if err != nil {
			return err
		}

		// Verify template repo exists
		var templateRepo struct{ FullName string `json:"full_name"` }
		if err := client.Get(fmt.Sprintf("repos/%s/%s", templateOwner, templateName), &templateRepo); err != nil {
			return fmt.Errorf("template repo %q not found: %w", template, err)
		}

		// Record the assignment before creating anything, so a classroom file
		// that can't be written stops the run instead of leaving repos behind
		// that the file doesn't know about
		if c.AddAssignment(assgn) {
			if distributeDryRun {
				fmt.Printf("# would add assignment %s to %s\n", assgn, classroomFile)
			} else {
				if err := internal.SaveClassroom(classroomFile, c); err != nil {
					return fmt.Errorf("could not record assignment in %s: %w", classroomFile, err)
				}
				fmt.Printf("Added assignment %s to %s\n", assgn, classroomFile)
			}
		}

		for _, student := range students {
			repoName := internal.RepoName(c.Name, assgn, student.GitHub)
			org := c.Org
			label := studentLabel(student)

			exists, err := repoExists(client, org, repoName)
			if err != nil {
				fmt.Printf("%s: failed to check if repo %s exists: %v\n", label, repoName, err)
				continue
			}

			if !exists && distributeDryRun {
				fmt.Printf("# %s: no repo yet\n", label)
				fmt.Printf("gh api -X POST /repos/%s/%s/generate -f owner=%s -f name=%s -f private=true\n",
					templateOwner, templateName, org, repoName)
				fmt.Printf("gh api -X PUT /repos/%s/%s/collaborators/%s -f permission=write\n",
					org, repoName, student.GitHub)
				continue
			}

			created := ""
			if !exists {
				// Create repo from template
				body := map[string]interface{}{
					"owner":   org,
					"name":    repoName,
					"private": true,
				}
				bodyBytes, _ := json.Marshal(body)
				var createdRepo struct{ FullName string `json:"full_name"` }
				if err := client.Post(fmt.Sprintf("repos/%s/%s/generate", templateOwner, templateName), bytes.NewReader(bodyBytes), &createdRepo); err != nil {
					fmt.Printf("%s: failed to create repo %s: %v\n", label, repoName, err)
					continue
				}
				created = "repo created, "
			}

			// Look up access before adding, since the add changes it
			state, err := accessState(client, org, repoName, student.GitHub)
			if err != nil {
				fmt.Printf("warning: failed to check access to %s: %v\n", repoName, err)
			}

			if distributeDryRun {
				fmt.Printf("# %s: %s\n", label, describeState(state, org, repoName))
				// Expired invites are only reported, so don't add the student again
				if state != stateExpired {
					fmt.Printf("gh api -X PUT /repos/%s/%s/collaborators/%s -f permission=write\n",
						org, repoName, student.GitHub)
				}
				continue
			}

			if state == stateExpired {
				fmt.Printf("%s: %s%s\n", label, created, describeState(state, org, repoName))
				continue
			}

			// Add student as outside collaborator with write access (idempotent,
			// so this also repairs repos where a prior run's invite failed)
			collabBody := map[string]string{"permission": "write"}
			collabBytes, _ := json.Marshal(collabBody)
			var collabResp struct{}
			if err := client.Put(fmt.Sprintf("repos/%s/%s/collaborators/%s", org, repoName, student.GitHub), bytes.NewReader(collabBytes), &collabResp); err != nil {
				fmt.Printf("%s: %sfailed to add as collaborator: %v\n", label, created, err)
				continue
			}
			if state == stateNone {
				state = "invite sent"
			}
			fmt.Printf("%s: %s%s\n", label, created, describeState(state, org, repoName))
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

// A student's access to their repo, worded as it is printed.
const (
	stateAccess  = "has access"
	statePending = "invite pending"
	stateExpired = "invite expired"
	stateNone    = "not invited"
	stateUnknown = "access unknown"
)

// accessState reports username's access to org/name. An unaccepted invitation
// is checked first; usernames are matched case-insensitively.
func accessState(client *api.RESTClient, org, name, username string) (string, error) {
	var invites []struct {
		Expired bool
		Invitee struct{ Login string }
	}
	if err := client.Get(fmt.Sprintf("repos/%s/%s/invitations?per_page=100", org, name), &invites); err != nil {
		return stateUnknown, err
	}
	for _, inv := range invites {
		if !strings.EqualFold(inv.Invitee.Login, username) {
			continue
		}
		if inv.Expired {
			return stateExpired, nil
		}
		return statePending, nil
	}

	// 204 means username is a collaborator, 404 means they are not
	err := client.Get(fmt.Sprintf("repos/%s/%s/collaborators/%s", org, name, username), nil)
	if err == nil {
		return stateAccess, nil
	}
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
		return stateNone, nil
	}
	return stateUnknown, err
}

// describeState adds a link to the repo's access settings to the states where
// an invite is still unaccepted, so it can be managed from there.
func describeState(state, org, name string) string {
	if state != statePending && state != stateExpired {
		return state
	}
	return fmt.Sprintf("%s https://github.com/%s/%s/settings/access", state, org, name)
}

// studentLabel names a student in output, falling back to the username when
// the roster has no name.
func studentLabel(s internal.Student) string {
	if s.Name == "" {
		return s.GitHub
	}
	return fmt.Sprintf("%s (%s)", s.Name, s.GitHub)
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
