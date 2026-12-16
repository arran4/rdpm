package rdpm

import (
	"slices"
	"strings"
	"testing"
)

// All search fixtures are local values, never cloned repositories. Public
// project names are representative examples, not an exhaustive live inventory.
func mockProjects(names ...string) []Project {
	var ps []Project
	for _, name := range names {
		ps = append(ps, Project{Path: "/projects/" + name, Name: name, Kind: "git"})
	}
	return ps
}

func projectNames(ps []Project) []string {
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	return names
}

func TestShellExactMatchBeforeFourteenOtherMatches(t *testing.T) {
	projects := mockProjects(
		"a-shell", "bash-shell", "c-shell", "dev-shell", "e-shell",
		"f-shell", "g-shell", "h-shell", "i-shell", "j-shell",
		"k-shell", "l-shell", "m-shell", "n-shell", "Shell",
		"shell-tools", "shellfish", "unrelated",
	)
	for _, query := range []string{"shell", "Shell", "SHELL", " shell "} {
		got := filterProjects(projects, query)
		if len(got) != 17 || got[0].Name != "Shell" {
			t.Errorf("%q: expected Shell first among 17 matches, got %v", query, projectNames(got))
		}
	}
}

func TestProjectSearchOrdering(t *testing.T) {
	for _, tt := range []struct {
		name  string
		query string
		names []string
		want  []string
	}{
		{
			name:  "prefix, word, substring, fuzzy",
			query: "shell",
			names: []string{"s-h-e-l-l", "microshell", "PowerShell", "shellfish", "a-shell", "shell-tools", "Shell", "unrelated"},
			want:  []string{"Shell", "shell-tools", "shellfish", "a-shell", "PowerShell", "microshell", "s-h-e-l-l"},
		},
		{
			name:  "public repositories exact initials",
			query: "GTI",
			names: []string{"git-tag-inc-action", "git-tag-inc", "go-subcommand", "gti-helper"},
			want:  []string{"git-tag-inc", "gti-helper", "git-tag-inc-action"},
		},
		{
			name:  "exact name wins over initials",
			query: "GTI",
			names: []string{"git-tag-inc-action", "git-tag-inc", "GTI"},
			want:  []string{"GTI", "git-tag-inc", "git-tag-inc-action"},
		},
		{
			name:  "acronym with more words",
			query: "GTIA",
			names: []string{"git-tag-inc", "git-tag-inc-action", "gti-archive"},
			want:  []string{"git-tag-inc-action", "gti-archive"},
		},
		{
			name:  "hyphens underscores dots spaces",
			query: "ABC",
			names: []string{"alpha-beta-charlie", "alpha_beta_charlie", "alpha.beta.charlie", "alpha beta charlie", "a_b_c", "alphabetic"},
			want:  []string{"a_b_c", "alpha beta charlie", "alpha-beta-charlie", "alpha.beta.charlie", "alpha_beta_charlie", "alphabetic"},
		},
		{
			name:  "camel case and uppercase run",
			query: "DCP",
			names: []string{"datastoreConnectionPool", "datastore-connection-pool", "data-cache-proxy", "dcp-tools"},
			want:  []string{"data-cache-proxy", "datastoreConnectionPool", "datastore-connection-pool", "dcp-tools"},
		},
		{
			name:  "normalized full words",
			query: "go subcommand",
			names: []string{"go-subcommand-helper", "subcommand-go", "go-subcommand", "golang-ical", "go-playerctl"},
			want:  []string{"go-subcommand", "go-subcommand-helper", "subcommand-go"},
		},
		{
			name:  "multiword and fuzzy",
			query: "gosub cmd",
			names: []string{"go-subcommand", "go-subcommand-helper", "go-cmd", "go-submarine"},
			want:  []string{"go-subcommand", "go-subcommand-helper"},
		},
		{
			name:  "fuzzy compactness",
			query: "gti",
			names: []string{"g-many-letters-t-i", "g-t-i", "git-tag-inc", "gti-tools"},
			want:  []string{"gti-tools", "g-t-i", "git-tag-inc", "g-many-letters-t-i"},
		},
		{
			name:  "no match",
			query: "zzzzzz",
			names: []string{"pull-packager", "golang-ical", "git-tag-inc"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ps := mockProjects(tt.names...)
			if got := projectNames(filterProjects(ps, tt.query)); !slices.Equal(got, tt.want) {
				t.Fatalf("%q: got %v; want %v", tt.query, got, tt.want)
			}
			slices.Reverse(ps)
			if got := projectNames(filterProjects(ps, tt.query)); !slices.Equal(got, tt.want) {
				t.Fatalf("reversed input: got %v; want %v", got, tt.want)
			}
		})
	}
}

func TestPublicRepositoryAcronyms(t *testing.T) {
	projects := mockProjects(
		"go-subcommand", "golang-ical", "go-qt-windows-64-shared-action",
		"go-rfc5849-hmac", "Great-Library-of-Environ", "bitbucket-to-gitlab",
		"dropbox-sdk-go-unofficial", "datastoreConnectionPool", "git-tag-inc",
		"git-tag-inc-action", "flutter_google_datastore", "send_to_linkwarden",
		"arrans_overlay_workflow_builder", "pull-packager", "HTTPServer",
		"GoSubCommand", "École-Test",
	)
	for query, want := range map[string]string{
		"GS": "go-subcommand", "GI": "golang-ical", "GQW6SA": "go-qt-windows-64-shared-action",
		"GRH": "go-rfc5849-hmac", "GLOE": "Great-Library-of-Environ",
		"BTG": "bitbucket-to-gitlab", "DSGU": "dropbox-sdk-go-unofficial",
		"DCP": "datastoreConnectionPool", "GTI": "git-tag-inc", "GTIA": "git-tag-inc-action",
		"FGD": "flutter_google_datastore", "STL": "send_to_linkwarden",
		"AOWB": "arrans_overlay_workflow_builder", "PP": "pull-packager",
		"HS": "HTTPServer", "GSC": "GoSubCommand", "ÉT": "École-Test",
	} {
		t.Run(query, func(t *testing.T) {
			got := filterProjects(projects, query)
			if len(got) == 0 || got[0].Name != want {
				t.Fatalf("got %v; want %q first", projectNames(got), want)
			}
		})
	}
}

func TestSearchPathFallbackAndEmptyQuery(t *testing.T) {
	ps := []Project{
		{Path: "/work/Shell/aaa", Name: "aaa"},
		{Path: "/work/other/Shell", Name: "Shell"},
		{Path: "/work/other/shell-helper", Name: "shell-helper"},
		{Path: "/work/Shell/bbb", Name: "bbb"},
	}
	before := slices.Clone(ps)
	if got := projectNames(filterProjects(ps, "shell")); !slices.Equal(got, []string{"Shell", "shell-helper", "aaa", "bbb"}) {
		t.Fatal(got)
	}
	if got := projectNames(filterProjects(ps, "shell bbb")); !slices.Equal(got, []string{"bbb"}) {
		t.Fatal(got)
	}
	if got := projectNames(filterProjects(ps, "/work/other")); !slices.Equal(got, []string{"Shell", "shell-helper"}) {
		t.Fatal(got)
	}
	for _, query := range []string{"", "  "} {
		got := filterProjects(ps, query)
		if !slices.Equal(got, before) {
			t.Fatal("empty query changed discovery order", got)
		}
		got[0].Name = "changed"
	}
	if !slices.Equal(ps, before) {
		t.Fatal("filter modified the source list")
	}
}

func TestNameWords(t *testing.T) {
	for name, want := range map[string]string{
		"go-qt_windows.64 shared-action": "go qt windows 64 shared action",
		"HTTPServer":                     "HTTP Server",
		"GoSubCommand":                   "Go Sub Command",
		"datastoreConnectionPool":        "datastore Connection Pool",
		"École-Test":                     "École Test",
		"___":                            "",
	} {
		if got := strings.Join(nameWords(name), " "); got != want {
			t.Errorf("%q: got %q; want %q", name, got, want)
		}
	}
}
