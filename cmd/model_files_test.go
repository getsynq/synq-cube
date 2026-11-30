package cmd_test

import (
	"os"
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

func (s *UploadSuite) TestAModelDirThatIsNotADirectoryIsRefused() {
	err := s.run("upload", "--input", s.productionSnapshotFile(), "--dry-run", "--model-dir", filepath.Join(s.T().TempDir(), "missing"))

	s.Require().Error(err)
	s.Contains(err.Error(), "--model-dir")
}
