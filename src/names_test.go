package parity

import "testing"

func TestSwapNames(t *testing.T) {
	swaps := []Swap{{From: "blueprint", To: "starkeep"}, {From: "Blueprint", To: "Starkeep"}}
	cases := []struct {
		name string
		text string
		want string
	}{
		{"swaps each listed spelling as a whole word", "Blueprint is blueprint", "Starkeep is starkeep"},
		{"swaps a word bounded by punctuation", "blueprint.client.ts and @onclick/blueprint", "starkeep.client.ts and @onclick/starkeep"},
		{"swaps the first part of a camelCase word", "blueprintTheme", "starkeepTheme"},
		{"leaves a word inside a longer lowercase word alone", "myblueprint and blueprints", "myblueprint and blueprints"},
		{"leaves a spelling no swap lists alone", "BLUEPRINT", "BLUEPRINT"},
		{"swaps a word after a non-ASCII letter, never splitting the letter", "éblueprint", "éstarkeep"},
		{"swaps a word bounded by a hyphen or an underscore", "blueprint-api and blueprint_db", "starkeep-api and starkeep_db"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := swapNames(c.text, swaps); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}

	t.Run("swaps a later part of a camelCase word", func(t *testing.T) {
		parts := []Swap{{From: "Note", To: "Bookmark"}, {From: "note", To: "bookmark"}}

		if got := swapNames("noteId, getNoteNullable and NoteRow", parts); got != "bookmarkId, getBookmarkNullable and BookmarkRow" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("swaps in one pass, never rewriting one swap's output with another", func(t *testing.T) {
		chained := []Swap{{From: "notes", To: "bookmark"}, {From: "bookmark", To: "link"}}

		if got := swapNames("notes and bookmark", chained); got != "bookmark and link" {
			t.Fatalf("got %q, want %q", got, "bookmark and link")
		}
	})
}

func TestFormsOf(t *testing.T) {
	cases := []struct {
		name    string
		folder  string
		plurals map[string]string
		want    NameForms
	}{
		{"gives every form of a one-word name", "bookmark", nil, NameForms{Camel: "bookmark", Pascal: "Bookmark", Upper: "BOOKMARK", Plural: "bookmarks", PluralPascal: "Bookmarks"}},
		{"joins a hyphenated name into camel, Pascal and upper snake case", "read-later", nil, NameForms{Camel: "readLater", Pascal: "ReadLater", Upper: "READ_LATER", Plural: "readLaters", PluralPascal: "ReadLaters"}},
		{"takes a plural the pattern names", "category", map[string]string{"category": "categories"}, NameForms{Camel: "category", Pascal: "Category", Upper: "CATEGORY", Plural: "categories", PluralPascal: "Categories"}},
		{"joins an underscored name and keeps digits", "auth_v2", nil, NameForms{Camel: "authV2", Pascal: "AuthV2", Upper: "AUTH_V2", Plural: "authV2s", PluralPascal: "AuthV2s"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := formsOf(c.folder, c.plurals); got != c.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestResolvedSwaps(t *testing.T) {
	pattern := Pattern{Swaps: []Swap{{From: "notes", To: "{names}"}, {From: "Notes", To: "{Names}"}, {From: "note", To: "{name}"}, {From: "Note", To: "{Name}"}, {From: "NOTE", To: "{NAME}"}}}

	swaps := resolvedSwaps(pattern.Swaps, formsOf("bookmark", nil))

	want := []Swap{{From: "notes", To: "bookmarks"}, {From: "Notes", To: "Bookmarks"}, {From: "note", To: "bookmark"}, {From: "Note", To: "Bookmark"}, {From: "NOTE", To: "BOOKMARK"}}
	if len(swaps) != len(want) {
		t.Fatalf("got %+v", swaps)
	}
	for index := range want {
		if swaps[index] != want[index] {
			t.Fatalf("got %+v", swaps)
		}
	}
}

func TestInstancePath(t *testing.T) {
	pattern := Pattern{From: "services/api/src/domains/notes", To: "services/api/src/domains/{name}", Files: map[string]string{"edges/{name}.db.ts": "{name}.db.ts"}}
	instance := Instance{Name: "bookmark", Folder: "services/api/src/domains/bookmark", Swaps: []Swap{{From: "notes", To: "bookmarks"}}, PathSwaps: []Swap{{From: "notes", To: "bookmark"}}}
	cases := []struct {
		name         string
		templatePath string
		want         string
	}{
		{"swaps a plural template file name to the instance's singular through the path swaps", "notes.router.ts", "services/api/src/domains/bookmark/bookmark.router.ts"},
		{"takes a path the files map names, its key naming the template example", "edges/notes.db.ts", "services/api/src/domains/bookmark/bookmark.db.ts"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := instancePath(pattern, instance, c.templatePath); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestFormsOfKeepsCamelCase(t *testing.T) {
	if forms := formsOf("mcpGrants", nil); forms.Camel != "mcpGrants" || forms.Pascal != "McpGrants" || forms.Upper != "MCP_GRANTS" {
		t.Fatalf("got %+v", forms)
	}
}

func TestFormsOfLowersAnAcronym(t *testing.T) {
	if forms := formsOf("API", nil); forms.Camel != "api" || forms.Pascal != "API" {
		t.Fatalf("an all-caps word lowers whole for camel case, got %+v", forms)
	}
}
