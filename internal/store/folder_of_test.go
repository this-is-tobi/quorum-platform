package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestFolderOfIsTheFolderAFileSitsIn(t *testing.T) {
	f := newCIFixture(t)
	for _, tc := range []struct{ name, file, want string }{
		{"a file under two folders", "src/a/b.ts", "src/a"},
		{"a file at the root", "b.ts", "."},
		{"a path that begins with a slash", "/x", "/"},
		{"a slash alone", "/", "/"},
		{"a folder under the slash", "/a/b", "/a"},
		{"a path that ends with a slash", "a/", "a"},
		{"a finding with no path", "", "."},
		{"letters of more than one byte", "é/ü/ß.ts", "é/ü"},
		{"a percent sign, an underscore and a character nobody sees", "50%_\u200b/a.ts", "50%_\u200b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
				return tx.QueryRow(context.Background(), `select folder_of($1)`, tc.file).Scan(&got)
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("folder_of(%q) is %q, want %q", tc.file, got, tc.want)
			}
		})
	}
}
