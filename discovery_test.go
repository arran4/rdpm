package rdpm

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestDiscoverFS(t *testing.T) {
	tree := fstest.MapFS{
		"checkout/.git/config":        {},
		"worktree/.git":               {Data: []byte("gitdir: /elsewhere")},
		"workspace/go.work":           {},
		"workspace/child/.git/config": {},
		"empty/file":                  {},
		".hidden/file":                {},
		"ordinary-file":               {},
	}
	got, err := discoverFS(tree, "/projects")
	if err != nil {
		t.Fatal(err)
	}
	want := []Project{
		{"/projects/checkout", "checkout", "git"},
		{"/projects/empty", "empty", "directory"},
		{"/projects/workspace", "workspace", "workspace"},
		{"/projects/worktree", "worktree", "worktree"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("discoverFS = %#v, want %#v", got, want)
	}
}
