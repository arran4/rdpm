package rdpm

import (
	"os"
	"path/filepath"
	"strings"
)

// Run is a subcommand `rdpm` -- Select and launch a development project.
// Type to filter local projects. Use arrows and Tab to navigate, F2 to select
// a branch, and Enter to launch. The default project root is
// $HOME/Documents/Projects.
//
// Flags:
//
//   root: --root Project directory; defaults to $HOME/Documents/Projects
//   query: ... Optional initial project search terms
func Run(root string, query ...string) error {
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, "Documents", "Projects")
	}
	path, err := rootPath(root)
	if err != nil {
		return err
	}
	return app(path, strings.Join(query, " "))
}
