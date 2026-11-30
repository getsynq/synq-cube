package modelfiles

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sampleFiles has the shapes of model files that declare cubes and views.
var sampleFiles = map[string]string{
	// One cube with its members, as most files have it.
	"cubes/orders.yml": `cubes:
  - name: orders
    public: false
    sql_table: SHOP.ORDERS
    joins:
      - name: customers
        relationship: many_to_one
    dimensions:
      - name: status
        sql: STATUS
`,
	// Items at the start of the line, a quoted name and a name after the other keys.
	"cubes/flat.yaml": `# Cubes of the shop
cubes:
- name: "line_items"
  sql_table: SHOP.LINE_ITEMS
- sql_table: SHOP.REFUNDS
  name: refunds
`,
	// Jinja statements between the items do not end the list. A macro of the file is not a cube.
	"cubes/templated.yml": `{%- set statuses = ["new", "paid"] %}
{% from "macros/common.yml" import status_dimensions %}

cubes:
  {%- if true %}
  - name: payments
    dimensions:
      {{ status_dimensions('payments_status') }}
  {%- endif %}

  - name: shipments
    sql_table: SHOP.SHIPMENTS
`,
	// A macro writes the cube with the name that the call gives it.
	"cubes/stores.yml": `cubes:
  - name: stores
    sql_table: SHOP.STORES

  {{ weights_subcube(
      parent_cube='stores',
      subcube_name='store_weights') }}
`,
	"macros/subcubes.yml": `{% macro weights_subcube(parent_cube, subcube_name) %}
  - name: {{ subcube_name }}
    sql: SELECT 1
{% endmacro %}
`,
	"views/sales.yml": `views:
  - name: sales
    cubes:
      - join_path: orders
        includes: "*"
`,
	"cubes/legacy.js": "cube(`legacy_orders`, {\n  sql: `SELECT 1`,\n});\nview('legacy_sales', { cubes: [] });\n",
	// A loop makes the names, so no name is in the text.
	"cubes/generated.yml": `cubes:
{%- for cube in python_cubes() %}
  - name: {{ cube.name }}
{%- endfor %}
`,
	// Two files declare one name.
	"cubes/copy_a.yml": "cubes:\n  - name: copied\n",
	"cubes/copy_b.yml": "cubes:\n  - name: copied\n",
	// A file that is not YAML or JavaScript is not read.
	"cubes/notes.md": "cubes:\n  - name: notes\n",
}

func TestFindTheFileThatDeclaresACubeOrAView(t *testing.T) {
	files := FromContents(sampleFiles)

	for name, want := range map[string]string{
		"orders":        "cubes/orders.yml",
		"line_items":    "cubes/flat.yaml",
		"refunds":       "cubes/flat.yaml",
		"payments":      "cubes/templated.yml",
		"shipments":     "cubes/templated.yml",
		"stores":        "cubes/stores.yml",
		"store_weights": "cubes/stores.yml",
		"sales":         "views/sales.yml",
		"legacy_orders": "cubes/legacy.js",
		"legacy_sales":  "cubes/legacy.js",
	} {
		file, match := files.File(name)
		assert.Equal(t, Found, match, name)
		assert.Equal(t, want, file, name)
	}

	for _, name := range []string{
		// Members, joins and the cubes of a view are not cubes.
		"status", "customers",
		// The argument of a macro call inside a member list is not a cube.
		"payments_status",
		"notes", "unknown",
	} {
		_, match := files.File(name)
		assert.Equal(t, NotFound, match, name)
	}

	_, match := files.File("copied")
	assert.Equal(t, Ambiguous, match)
}

// A file that declares a name wins over a file that gives the name to a macro, as the call can
// name a cube of another file (`parent_cube`).
func TestTheDeclarationWinsOverAMacroArgument(t *testing.T) {
	files := FromContents(map[string]string{
		"cubes/a.yml": "cubes:\n  - name: base\n",
		"cubes/b.yml": "cubes:\n  {{ child(parent_cube='base', subcube_name='child_of_base') }}\n",
		"cubes/c.yml": "cubes:\n  {{ child(parent_cube='base', subcube_name='other_child') }}\n",
	})

	file, match := files.File("base")
	assert.Equal(t, Found, match)
	assert.Equal(t, "cubes/a.yml", file)

	file, match = files.File("child_of_base")
	assert.Equal(t, Found, match)
	assert.Equal(t, "cubes/b.yml", file)
}

func TestResolveSortsWhatHasNoFile(t *testing.T) {
	result := FromContents(sampleFiles).Resolve([]string{"orders", "zeta", "copied", "alpha", "orders"})

	assert.Equal(t, map[string]string{"orders": "cubes/orders.yml"}, result.FileNames)
	assert.Equal(t, []string{"alpha", "zeta"}, result.NotFound)
	assert.Equal(t, []string{"copied"}, result.Ambiguous)
}

// Read gives the same result for the files of a directory as FromContents for their contents.
// Hidden files and directories are not model files.
func TestReadADirectory(t *testing.T) {
	fsys := fstest.MapFS{}
	for p, content := range sampleFiles {
		fsys[p] = &fstest.MapFile{Data: []byte(content)}
	}
	fsys[".cache/old.yml"] = &fstest.MapFile{Data: []byte("cubes:\n  - name: orders\n")}
	fsys["cubes/.draft.yml"] = &fstest.MapFile{Data: []byte("cubes:\n  - name: orders\n")}

	files, err := Read(fsys)
	require.NoError(t, err)

	assert.Equal(t, FromContents(sampleFiles), files)
	file, match := files.File("orders")
	assert.Equal(t, Found, match, "the hidden copies do not make the name ambiguous")
	assert.Equal(t, "cubes/orders.yml", file)
	assert.Equal(t, 10, files.Count(), "the Markdown file is not a model file")
}

// A file over MaxFileSize is cut. The names in its first part still count.
func TestALargeFileIsCut(t *testing.T) {
	content := "cubes:\n  - name: first\n" + strings.Repeat("# padding\n", MaxFileSize/10) + "  - name: last\n"
	files, err := Read(fstest.MapFS{"cubes/large.yml": &fstest.MapFile{Data: []byte(content)}})
	require.NoError(t, err)

	_, match := files.File("first")
	assert.Equal(t, Found, match)
	_, match = files.File("last")
	assert.Equal(t, NotFound, match)
}
