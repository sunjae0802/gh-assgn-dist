package internal

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRepoName(t *testing.T) {
	got := RepoName("witcomp1000-fall26", "a1", "alice")
	want := "witcomp1000-fall26-a1-alice"
	if got != want {
		t.Errorf("RepoName() = %q, want %q", got, want)
	}
}

func TestSaveAndLoadClassroom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CLASSROOM.yaml")

	c := &Classroom{
		Name:   "witcomp1000-fall26",
		Org:    "witcomp1000",
		Roster: "roster.csv",
	}

	if err := SaveClassroom(path, c); err != nil {
		t.Fatalf("SaveClassroom() error = %v", err)
	}

	got, err := LoadClassroom(path)
	if err != nil {
		t.Fatalf("LoadClassroom() error = %v", err)
	}

	if !reflect.DeepEqual(c, got) {
		t.Errorf("LoadClassroom() = %+v, want %+v", got, c)
	}
}

func TestAddAssignment(t *testing.T) {
	c := &Classroom{Name: "cs1", Org: "org", Roster: "roster.csv"}

	if !c.AddAssignment("a1") {
		t.Error("first AddAssignment(a1) = false, want true")
	}
	if !c.AddAssignment("a2") {
		t.Error("AddAssignment(a2) = false, want true")
	}
	if c.AddAssignment("a1") {
		t.Error("repeat AddAssignment(a1) = true, want false")
	}
	if want := []string{"a1", "a2"}; !reflect.DeepEqual(c.Assignments, want) {
		t.Errorf("Assignments = %v, want %v", c.Assignments, want)
	}
}

func TestSaveAndLoadClassroom_Assignments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "CLASSROOM.yaml")

	c := &Classroom{Name: "cs1", Org: "org", Roster: "roster.csv", Assignments: []string{"a1", "a2"}}
	if err := SaveClassroom(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := LoadClassroom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, got) {
		t.Errorf("LoadClassroom() = %+v, want %+v", got, c)
	}

	// A classroom with no assignments leaves the key out entirely
	empty := filepath.Join(t.TempDir(), "empty.yaml")
	if err := SaveClassroom(empty, &Classroom{Name: "cs1", Org: "org", Roster: "roster.csv"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(empty)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "assignments") {
		t.Errorf("empty classroom file mentions assignments:\n%s", data)
	}
}

func TestLoadClassroom_MissingFile(t *testing.T) {
	_, err := LoadClassroom(filepath.Join(t.TempDir(), "nope.yaml"))
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestDefaultClassroomFile(t *testing.T) {
	if DefaultClassroomFile != "classroom.yaml" {
		t.Errorf("DefaultClassroomFile = %q, want %q", DefaultClassroomFile, "classroom.yaml")
	}
}
