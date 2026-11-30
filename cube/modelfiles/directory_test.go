package modelfiles

import (
	"path"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var dataModelFiles = []string{"cubes/customers.yml", "cubes/orders.yml", "views/sales.yml"}

// modelUnder gives the files of the data model in a directory.
func modelUnder(directory string) []string {
	paths := make([]string, 0, len(dataModelFiles))
	for _, name := range dataModelFiles {
		paths = append(paths, path.Join(directory, name))
	}
	return paths
}

func TestDirectory(t *testing.T) {
	for name, tc := range map[string]struct {
		paths []string
		under string
		want  string
		found bool
	}{
		"no file":                 {},
		"the root of the project": {paths: modelUnder(""), want: "", found: true},
		"a directory":             {paths: modelUnder("a/b"), want: "a/b", found: true},
		"a name that only ends like a file is not the file": {
			paths: []string{"xcubes/orders.yml", "xcubes/customers.yml", "xviews/sales.yml"},
		},
		"a directory with only some of the files": {
			paths: []string{"model/cubes/orders.yml", "model/views/sales.yml"},
		},
		"two directories with the files and none is `model`": {
			paths: append(modelUnder("a"), modelUnder("b")...),
		},
		"two directories with the files and one is `model` under the project root": {
			paths: append(modelUnder("cube/model"), modelUnder("cube/backup")...), under: "cube", want: "cube/model", found: true,
		},
		"a directory beside the project root with the same start is outside it": {
			paths: modelUnder("cube-old/model"), under: "cube",
		},
		"the project root itself": {
			paths: modelUnder("cube"), under: "cube", want: "cube", found: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, found := Directory(tc.paths, dataModelFiles, tc.under)
			assert.Equal(t, tc.found, found)
			assert.Equal(t, tc.want, got)
		})
	}
}

// With no file name to look for, any directory is a guess.
func TestDirectoryNeedsAFileName(t *testing.T) {
	_, found := Directory(modelUnder("model"), nil, "")
	assert.False(t, found)
}

func TestListFilesSkipsWhatHoldsNoModelFile(t *testing.T) {
	fsys := fstest.MapFS{
		"model/cubes/orders.yml":                {},
		"model/views/sales.yaml":                {},
		"model/cubes/legacy.js":                 {},
		"model/globals.py":                      {},
		"README.md":                             {},
		".github/workflows/upload.yml":          {},
		"node_modules/some-package/config.yml":  {},
		"dashboards/node_modules/x/settings.js": {},
	}

	files, complete, err := ListFiles(fsys, 100)
	require.NoError(t, err)
	assert.True(t, complete)
	assert.Equal(t, []string{"model/cubes/legacy.js", "model/cubes/orders.yml", "model/views/sales.yaml"}, files)

	files, complete, err = ListFiles(fsys, 2)
	require.NoError(t, err)
	assert.False(t, complete)
	assert.Len(t, files, 2)
}
