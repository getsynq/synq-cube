package modelfiles

import (
	"io/fs"
	"path"
	"sort"
	"strings"
)

// DefaultDirectory is the directory of the data model in a new Cube project.
const DefaultDirectory = "model"

// Directory finds the directory of the data model from the files of a repository. Cube gives each
// cube and view a file name relative to that directory, so the directory is the one that has each
// of the file names.
//
// paths are the files of the repository, from its root, with `/` between the parts. fileNames are
// the file names that Cube gives (`cubes/orders.yml`). under limits the search to a directory and
// its subdirectories, for example the project root of a Cube Cloud deployment. Empty means the
// whole repository.
//
// If more than one directory has each file, DefaultDirectory under `under` wins. With no such
// directory, or with no file name, the result is false: the directory is a guess then.
func Directory(paths, fileNames []string, under string) (string, bool) {
	under = clean(under)
	present := make(map[string]bool, len(paths))
	for _, p := range paths {
		present[clean(p)] = true
	}
	names := make([]string, 0, len(fileNames))
	seen := map[string]bool{}
	for _, name := range fileNames {
		if name = clean(name); name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "", false
	}
	sort.Strings(names)

	// The directories that have the first file name.
	first := names[0]
	var directories []string
	for p := range present {
		directory, ok := strings.CutSuffix(p, first)
		if !ok || (directory != "" && !strings.HasSuffix(directory, "/")) {
			continue
		}
		directory = strings.TrimSuffix(directory, "/")
		if under != "" && directory != under && !strings.HasPrefix(directory, under+"/") {
			continue
		}
		directories = append(directories, directory)
	}
	sort.Strings(directories)

	var complete []string
	for _, directory := range directories {
		all := true
		for _, name := range names[1:] {
			if !present[clean(path.Join(directory, name))] {
				all = false
				break
			}
		}
		if all {
			complete = append(complete, directory)
		}
	}
	switch len(complete) {
	case 0:
		return "", false
	case 1:
		return complete[0], true
	}
	preferred := clean(path.Join(under, DefaultDirectory))
	for _, directory := range complete {
		if directory == preferred {
			return directory, true
		}
	}
	return "", false
}

// skippedDirectories are directories that hold no model file of the project.
var skippedDirectories = map[string]bool{"node_modules": true}

// ListFiles lists the model files of fsys, by their path from its root, sorted. It skips a file or
// a directory whose name starts with `.`, and `node_modules`. It stops after limit files, and then
// the second result is false.
func ListFiles(fsys fs.FS, limit int) ([]string, bool, error) {
	var files []string
	complete := true
	err := fs.WalkDir(fsys, ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && (strings.HasPrefix(entry.Name(), ".") || (entry.IsDir() && skippedDirectories[entry.Name()])) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !IsModelFile(p) {
			return nil
		}
		if len(files) >= limit {
			complete = false
			return fs.SkipAll
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	sort.Strings(files)
	return files, complete, nil
}

// clean gives a path from the root with `/` between the parts and no `/` at its start or its end.
// The root is "".
func clean(p string) string {
	cleaned := path.Clean("/" + strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"))
	return strings.TrimPrefix(cleaned, "/")
}
