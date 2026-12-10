package cube

import (
	"io/fs"
	"sort"

	"github.com/getsynq/synq-cube/cube/cubemeta"
	"github.com/getsynq/synq-cube/cube/modelfiles"
)

// FileNamesReport says what AddFileNames found.
type FileNamesReport struct {
	// ModelFiles counts the model files that were read.
	ModelFiles int
	// Wanted counts the cubes and the views of the snapshot that have no file name.
	Wanted int
	// Found counts the cubes and the views whose file was found.
	Found int
	// NotFound lists the cubes and the views that no model file declares, sorted.
	NotFound []string
	// Ambiguous lists the cubes and the views that more than one model file declares, sorted.
	Ambiguous []string
}

// AddFileNames finds the model file of each cube and view of the snapshot that has no file name,
// and puts it in Snapshot.FileNames. These are the cubes and the views that only a model export
// with no `file_name` has: Cube Cloud adds `file_name` to the model export in a later release. The root of fsys is the directory of the data model
// (the directory of Snapshot.ModelPath), so a path in it is the file name that Cube gives.
//
// The files are read with package modelfiles. A cube or a view that no file declares, or that more
// than one file declares, has no file name. A snapshot whose cubes and views all have a file name
// reads no file.
func AddFileNames(snapshot *Snapshot, fsys fs.FS) (FileNamesReport, error) {
	names, err := snapshot.NamesWithoutFile()
	if err != nil {
		return FileNamesReport{}, err
	}
	report := FileNamesReport{Wanted: len(names)}
	if len(names) == 0 {
		return report, nil
	}
	files, err := modelfiles.Read(fsys)
	if err != nil {
		return FileNamesReport{}, err
	}
	result := files.Resolve(names)
	report.ModelFiles = files.Count()
	report.Found = len(result.FileNames)
	report.NotFound = result.NotFound
	report.Ambiguous = result.Ambiguous
	if len(result.FileNames) > 0 {
		snapshot.FileNames = result.FileNames
	}
	return report, nil
}

// NamesWithoutFile lists the cubes and the views of the snapshot that have no file name, sorted.
// With a model export, these are the cubes and the views that only the model export has.
func (s *Snapshot) NamesWithoutFile() ([]string, error) {
	meta, err := s.wholeMeta()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range meta.Cubes {
		if entry.FileName == "" {
			names = append(names, entry.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// FileNamesOfDataModel lists the file names that Cube gives the cubes and the views of DataModel,
// each one time and sorted. A deployment in production gives them to the public cubes and views.
func (s *Snapshot) FileNamesOfDataModel() ([]string, error) {
	meta, err := cubemeta.Parse(s.DataModel)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for _, entry := range meta.Cubes {
		if entry.FileName != "" && !seen[entry.FileName] {
			seen[entry.FileName] = true
			names = append(names, entry.FileName)
		}
	}
	sort.Strings(names)
	return names, nil
}

// wholeMeta reads the data model with what only the model export has. A model export that does
// not read adds nothing, as for Coalesce Quality.
func (s *Snapshot) wholeMeta() (*cubemeta.Meta, error) {
	dataModel := s.DataModel
	if s.ModelExport != nil {
		if export, err := cubemeta.ParseModelExport(s.ModelExport); err == nil {
			if merged, _, err := export.AddTo(dataModel); err == nil {
				dataModel = merged
			}
		}
	}
	return cubemeta.Parse(dataModel)
}

// keepFileNames keeps the file names of the cubes and the views that the snapshot still has with
// no file name. A filter can remove a cube or a view, or the model export.
func keepFileNames(snapshot *Snapshot) (map[string]string, error) {
	if len(snapshot.FileNames) == 0 {
		return nil, nil
	}
	names, err := snapshot.NamesWithoutFile()
	if err != nil {
		return nil, err
	}
	kept := map[string]string{}
	for _, name := range names {
		if file, ok := snapshot.FileNames[name]; ok {
			kept[name] = file
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	return kept, nil
}
