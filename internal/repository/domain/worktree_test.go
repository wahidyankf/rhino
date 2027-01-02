package domain_test

import (
	"testing"

	"github.com/wahidyankf/rhino/internal/repository/domain"
)

// linkedFiles is the git directory of a linked worktree at gitdir: its commondir and its back-link.
func linkedFiles(gitdir, common, back string) map[string]string {
	return map[string]string{gitdir + "/commondir": common, gitdir + "/gitdir": back}
}

func TestLinkedPrimaryRootResolvesOnlyALinkedWorktree(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, gitFile string
		files         map[string]string
		want          string
		ok            bool
	}{
		{"absolute gitdir, relative commondir, back-link", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "/p", true},
		{"relative gitdir resolved from the worktree", "gitdir: ../p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "/p", true},
		{"absolute commondir", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "/p/.git\n", "/work/.git\n"), "/p", true},
		{"no gitdir prefix", "not a gitdir\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/work/.git\n"), "", false},
		{"empty gitdir", "gitdir:   \n", nil, "", false},
		{"no commondir (separate git directory)", "gitdir: /p/.git/worktrees/w\n", map[string]string{"/p/.git/worktrees/w/gitdir": "/work/.git\n"}, "", false},
		{"empty commondir", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "  \n", "/work/.git\n"), "", false},
		{"bare repository: common base name is not .git", "gitdir: /b/bare.git/worktrees/w\n", linkedFiles("/b/bare.git/worktrees/w", "../..\n", "/work/.git\n"), "", false},
		{"submodule: git directory is not under worktrees", "gitdir: /p/.git/modules/sub\n", linkedFiles("/p/.git/modules/sub", "../..\n", "/work/.git\n"), "", false},
		{"commondir names an unrelated repository", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "/other/.git\n", "/work/.git\n"), "", false},
		{"back-link names another worktree", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "/elsewhere/.git\n"), "", false},
		{"relative back-link, as git worktree --relative-paths writes it", "gitdir: ../p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "../../../../work/.git\n"), "/p", true},
		{"relative back-link names another worktree", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "../work/.git\n"), "", false},
		{"empty back-link", "gitdir: /p/.git/worktrees/w\n", linkedFiles("/p/.git/worktrees/w", "../..\n", "  \n"), "", false},
		{"no back-link", "gitdir: /p/.git/worktrees/w\n", map[string]string{"/p/.git/worktrees/w/commondir": "../..\n"}, "", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, ok := domain.LinkedPrimaryRoot("/work", testCase.gitFile, func(file string) (string, bool) {
				text, found := testCase.files[file]
				return text, found
			})
			if got != testCase.want || ok != testCase.ok {
				t.Fatalf("LinkedPrimaryRoot = %q, %v; want %q, %v", got, ok, testCase.want, testCase.ok)
			}
		})
	}
}
