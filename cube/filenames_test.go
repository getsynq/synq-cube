package cube_test

import (
	"testing"
	"testing/fstest"

	"github.com/getsynq/synq-cube/cube"
	"github.com/getsynq/synq-cube/cube/cubetest"
	"github.com/stretchr/testify/require"
)

// modelDirectory has the model files of the recording, as the sample project has them.
func modelDirectory() fstest.MapFS {
	return fstest.MapFS{
		"cubes/products.yml": {Data: []byte(`cubes:
  - name: products
    sql_table: SHOP.PRODUCTS
  - name: product_snapshots
    public: false
    sql_table: SHOP.PRODUCT_SNAPSHOTS
`)},
		"views/customer_360.yml": {Data: []byte(`views:
  - name: customer_360
    cubes:
      - join_path: customers
  - name: events_internal
    public: false
    cubes:
      - join_path: events
`)},
		"cubes/orders.yml": {Data: []byte("cubes:\n  - name: orders\n")},
	}
}

func privateSnapshot() *cube.Snapshot {
	return &cube.Snapshot{DataModel: cubetest.PublicMetaExtended(), ModelExport: cubetest.ModelExport()}
}

// The model export gives the private cube and the private view no file name. The model files of
// the checkout give it.
func TestAddFileNamesFindsTheFilesOfThePrivateCubesAndViews(t *testing.T) {
	snapshot := privateSnapshot()
	names, err := snapshot.NamesWithoutFile()
	require.NoError(t, err)
	require.Equal(t, []string{"events_internal", "product_snapshots"}, names)

	report, err := cube.AddFileNames(snapshot, modelDirectory())
	require.NoError(t, err)

	require.Equal(t, map[string]string{
		"product_snapshots": "cubes/products.yml",
		"events_internal":   "views/customer_360.yml",
	}, snapshot.FileNames)
	require.Equal(t, cube.FileNamesReport{ModelFiles: 3, Wanted: 2, Found: 2}, report)
}

// A name that no file declares has no file name, and the report lists it.
func TestAddFileNamesReportsWhatItDidNotFind(t *testing.T) {
	files := modelDirectory()
	delete(files, "views/customer_360.yml")
	files["cubes/copy.yml"] = &fstest.MapFile{Data: []byte("cubes:\n  - name: product_snapshots\n")}
	snapshot := privateSnapshot()

	report, err := cube.AddFileNames(snapshot, files)
	require.NoError(t, err)

	require.Nil(t, snapshot.FileNames)
	require.Equal(t, []string{"events_internal"}, report.NotFound)
	require.Equal(t, []string{"product_snapshots"}, report.Ambiguous)
}

// Without a model export each cube and view has its file name from Cube, so no file is read.
func TestAddFileNamesReadsNoFileWhenEachCubeHasOne(t *testing.T) {
	snapshot := &cube.Snapshot{DataModel: cubetest.PublicMetaExtended()}

	report, err := cube.AddFileNames(snapshot, fstest.MapFS{"broken.yml": {Mode: 0o200}})
	require.NoError(t, err)

	require.Nil(t, snapshot.FileNames)
	require.Equal(t, cube.FileNamesReport{}, report)
}

// A filter that removes the model export removes the private cubes and views, and their file
// names with them.
func TestAFilterKeepsTheFileNamesOfWhatStays(t *testing.T) {
	snapshot := privateSnapshot()
	_, err := cube.AddFileNames(snapshot, modelDirectory())
	require.NoError(t, err)

	// A filter that removes a cube removes the model export, and with it each private cube.
	kept, _, err := cube.Filter{Exclude: []string{"orders"}}.Apply(snapshot)
	require.NoError(t, err)
	require.Nil(t, kept.FileNames)

	kept, _, err = cube.Filter{SkipMemberSQL: true}.Apply(snapshot)
	require.NoError(t, err)
	require.Equal(t, snapshot.FileNames, kept.FileNames, "a filter that keeps the model export keeps the file names")
}

// A model export with `file_name` gives each private cube and view its file, so AddFileNames reads
// no file.
func TestAddFileNamesReadsNoFileWhenTheModelExportHasTheFileNames(t *testing.T) {
	snapshot := privateSnapshot()
	snapshot.ModelExport = []byte(`{"data": [
		{"type": "cube", "name": "product_snapshots", "public": false, "file_name": "cubes/products.yml"},
		{"type": "view", "name": "events_internal", "public": false, "file_name": "views/customer_360.yml"}
	]}`)
	names, err := snapshot.NamesWithoutFile()
	require.NoError(t, err)
	require.Empty(t, names)

	report, err := cube.AddFileNames(snapshot, fstest.MapFS{"broken.yml": {Mode: 0o200}})
	require.NoError(t, err)
	require.Nil(t, snapshot.FileNames)
	require.Equal(t, cube.FileNamesReport{}, report)
}
