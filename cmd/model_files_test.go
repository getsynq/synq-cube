package cmd_test

import (
	"os"
	"os/exec"
	"path/filepath"
)

// writeModelDir writes the model files of the private cube and the private view of the recording.
func (s *UploadSuite) writeModelDir() string {
	dir := s.T().TempDir()
	files := map[string]string{
		"cubes/products.yml":     "cubes:\n  - name: products\n  - name: product_snapshots\n    public: false\n",
		"views/customer_360.yml": "views:\n  - name: customer_360\n  - name: events_internal\n    public: false\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		s.Require().NoError(os.MkdirAll(filepath.Dir(path), 0o755))
		s.Require().NoError(os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// The model export gives the private cube and view no file name. The model files of --model-dir
// give it, and the snapshot sends it.
func (s *UploadSuite) TestTheModelFilesGiveThePrivateCubesTheirFile() {
	dir := s.writeModelDir()
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--input", s.productionSnapshotFile(), "--dry-run", "--output", output, "--model-dir", dir))

	s.Equal(map[string]string{
		"product_snapshots": "cubes/products.yml",
		"events_internal":   "views/customer_360.yml",
	}, s.readSnapshotFile(output).GetFileNames())
	s.Contains(s.stdout.String(), "Files of the private cubes and views: 2 of 2 found in 2 model files of "+dir+"\n")
}

// A name that no model file declares has no file name, and the summary names it.
func (s *UploadSuite) TestTheSummaryNamesThePrivateCubesWithNoFile() {
	dir := s.writeModelDir()
	s.Require().NoError(os.Remove(filepath.Join(dir, "views", "customer_360.yml")))
	s.T().Setenv("CUBE_MODEL_DIR", dir)

	s.Require().NoError(s.run("upload", "--input", s.productionSnapshotFile(), "--dry-run"))

	out := s.stdout.String()
	s.Contains(out, "1 of 2 found in 1 model files")
	s.Contains(out, "No model file declares: events_internal\n")
}

// With --input the command reads no model file unless --model-dir is set.
func (s *UploadSuite) TestASnapshotFileReadsNoModelFileByDefault() {
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--input", s.productionSnapshotFile(), "--dry-run", "--output", output))

	s.Empty(s.readSnapshotFile(output).GetFileNames())
	s.NotContains(s.stdout.String(), "Files of the private cubes and views")
}

// recordedFileNames are the file names that the recording gives its cubes and views.
var recordedFileNames = []string{
	"cubes/calendar.yml", "cubes/customers.yml", "cubes/events.yml", "cubes/extends_products.yml", "cubes/order_items.yml",
	"cubes/orders.yml", "cubes/other_sources.yml", "cubes/pg_products.js", "cubes/products.yml", "cubes/python_generated.yml",
	"views/customer_360.yml", "views/extends_orders_overview.yml", "views/order_items_detail.yml", "views/orders_overview.yml",
}

// writeFiles writes empty files under a directory.
func (s *UploadSuite) writeFiles(dir string, names ...string) {
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		s.Require().NoError(os.MkdirAll(filepath.Dir(path), 0o755))
		s.Require().NoError(os.WriteFile(path, nil, 0o600))
	}
}

// gitInit makes s.workDir a git checkout with a remote.
func (s *UploadSuite) gitInit() {
	if _, err := exec.LookPath("git"); err != nil {
		s.T().Skip("no git binary")
	}
	for _, args := range [][]string{
		{"init", "--quiet", "--initial-branch", "main"},
		{"remote", "add", "origin", "https://github.com/example/analytics.git"},
	} {
		command := exec.CommandContext(s.T().Context(), "git", args...)
		command.Dir = s.workDir
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := command.CombinedOutput()
		s.Require().NoError(err, string(out))
	}
}

// The data model is in a directory that is not `model`. The file names of Cube find it, and it is
// the model path of the snapshot too. A directory with only some of the files does not count.
func (s *UploadSuite) TestTheModelDirectoryIsFoundFromTheFileNamesOfCube() {
	s.gitInit()
	for _, name := range recordedFileNames {
		s.writeFiles(s.workDir, "semantic/cube/model/"+name)
	}
	s.writeFiles(s.workDir, "model/cubes/orders.yml", "backup/cubes/orders.yml")
	s.setCollection()
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--dry-run", "--output", output))

	s.Equal("semantic/cube/model", s.readSnapshotFile(output).GetModelPath())
	s.Contains(s.stdout.String(), filepath.Join("semantic", "cube", "model")+" (found from the file names of Cube)\n")
}

// A model path of the settings wins over the directory that the file names find.
func (s *UploadSuite) TestTheModelPathOfTheSettingsWins() {
	s.gitInit()
	for _, name := range recordedFileNames {
		s.writeFiles(s.workDir, "semantic/model/"+name)
	}
	s.setCollection()
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--dry-run", "--output", output, "--model-path", "other"))

	s.Equal("other", s.readSnapshotFile(output).GetModelPath())
	s.NotContains(s.stdout.String(), "found from the file names of Cube")
}

// --no-git-context reads nothing from the checkout: the command finds the model files under the
// working directory, and the snapshot has no model path.
func (s *UploadSuite) TestNoGitContextSendsNoModelPathFromTheCheckout() {
	s.gitInit()
	for _, name := range recordedFileNames {
		s.writeFiles(s.workDir, "semantic/model/"+name)
	}
	s.setCollection()
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--dry-run", "--output", output, "--no-git-context"))

	s.Nil(s.readSnapshotFile(output).ModelPath)
	s.Contains(s.stdout.String(), "Model directory: "+filepath.Join(s.workDir, "semantic", "model")+" (found from the file names of Cube)\n")
}

// With no git checkout the command still finds the model files, but it knows no model path.
func (s *UploadSuite) TestWithNoCheckoutTheModelFilesAreFoundAndNoModelPathIsSent() {
	for _, name := range recordedFileNames {
		s.writeFiles(s.workDir, "cube/model/"+name)
	}
	s.setCollection()
	output := filepath.Join(s.T().TempDir(), "snapshot.json")

	s.Require().NoError(s.run("upload", "--dry-run", "--output", output))

	s.Nil(s.readSnapshotFile(output).ModelPath)
	s.Contains(s.stdout.String(), "Model directory: "+filepath.Join(s.workDir, "cube", "model")+" (found from the file names of Cube)\n")
}

func (s *UploadSuite) TestAModelDirThatIsNotADirectoryIsRefused() {
	err := s.run("upload", "--input", s.productionSnapshotFile(), "--dry-run", "--model-dir", filepath.Join(s.T().TempDir(), "missing"))

	s.Require().Error(err)
	s.Contains(err.Error(), "--model-dir")
}
