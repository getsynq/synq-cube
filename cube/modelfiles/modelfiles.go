// Package modelfiles finds the model file that declares each cube and each view of a Cube data
// model.
//
// The model export of Cube Cloud gives a cube or a view no file name. The model files say where
// each one is declared. The uploader reads the files from the checkout of the data model, and
// Coalesce Quality reads them from a git integration. Both give the files as an fs.FS, so both find
// the same file for each name.
//
// The package reads the text of the files. It does not render Jinja, and it does not run
// JavaScript or Python. A name that only a template makes (a loop over a list, a value of Python
// code) is not found.
package modelfiles

import (
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Extensions are the extensions of the model files that Read reads. Cube declares cubes and views in
// YAML and in JavaScript.
var Extensions = []string{".yml", ".yaml", ".js"}

// MaxFileSize is the largest part of one file that Read reads. A larger file is cut, and the names
// in its first part still count.
const MaxFileSize = 4 << 20

// Match is the result of the search for the model file of one name.
type Match int

const (
	// NotFound means that no model file declares the name.
	NotFound Match = iota
	// Found means that exactly one model file declares the name.
	Found
	// Ambiguous means that more than one model file declares the name. The name has no file.
	Ambiguous
)

// Files knows which model file declares each cube and each view.
type Files struct {
	// declared has the files that declare each name in a `name:` line or a `cube(...)` call.
	declared map[string][]string
	// macroArguments has the files that give each name as a text argument of a Jinja call in the
	// list of the cubes or the views. A macro then writes the cube or the view with that name.
	macroArguments map[string][]string
	// count is the count of the model files that were read.
	count int
}

// Read reads the model files of a data model. The root of fsys is the directory of the data model,
// so the path of a file is the file name that Cube gives for its cubes and views. A file with
// another extension than Extensions, and a directory or a file whose name starts with `.`, are not
// read.
func Read(fsys fs.FS) (*Files, error) {
	contents := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !IsModelFile(p) {
			return nil
		}
		file, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		content, err := io.ReadAll(io.LimitReader(file, MaxFileSize))
		if err != nil {
			return err
		}
		contents[p] = string(content)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return FromContents(contents), nil
}

// IsModelFile reports whether a path has the extension of a model file.
func IsModelFile(p string) bool {
	extension := strings.ToLower(path.Ext(p))
	for _, known := range Extensions {
		if extension == known {
			return true
		}
	}
	return false
}

// FromContents reads model files that the caller already has, by their path relative to the
// directory of the data model. A path with another extension than Extensions is not read.
func FromContents(contents map[string]string) *Files {
	f := &Files{declared: map[string][]string{}, macroArguments: map[string][]string{}}
	paths := make([]string, 0, len(contents))
	for p := range contents {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		var declared, arguments []string
		switch strings.ToLower(path.Ext(p)) {
		case ".yml", ".yaml":
			declared, arguments = yamlDeclarations(contents[p])
		case ".js":
			declared = jsDeclarations(contents[p])
		default:
			continue
		}
		f.count++
		for _, name := range unique(declared) {
			f.declared[name] = append(f.declared[name], p)
		}
		for _, name := range unique(arguments) {
			f.macroArguments[name] = append(f.macroArguments[name], p)
		}
	}
	return f
}

// Count is the count of the model files that were read.
func (f *Files) Count() int { return f.count }

// File gives the model file of a cube or a view. A file that declares the name wins over a file
// that gives it to a macro, as a macro call can also name a cube of another file. If more than one
// file declares the name, the name has no file, as each file would be a guess.
func (f *Files) File(name string) (string, Match) {
	for _, files := range [][]string{f.declared[name], f.macroArguments[name]} {
		switch len(files) {
		case 0:
			continue
		case 1:
			return files[0], Found
		default:
			return "", Ambiguous
		}
	}
	return "", NotFound
}

// Result is the model file of each of a list of names.
type Result struct {
	// FileNames has the file of each name that one model file declares.
	FileNames map[string]string
	// NotFound lists the names that no model file declares, sorted.
	NotFound []string
	// Ambiguous lists the names that more than one model file declares, sorted.
	Ambiguous []string
}

// Resolve finds the model file of each name.
func (f *Files) Resolve(names []string) Result {
	result := Result{FileNames: map[string]string{}}
	for _, name := range unique(names) {
		file, match := f.File(name)
		switch match {
		case Found:
			result.FileNames[name] = file
		case Ambiguous:
			result.Ambiguous = append(result.Ambiguous, name)
		case NotFound:
			result.NotFound = append(result.NotFound, name)
		}
	}
	sort.Strings(result.NotFound)
	sort.Strings(result.Ambiguous)
	return result
}

var (
	// topLevelList is a key at the start of a line that holds the cubes or the views of a file.
	topLevelList = regexp.MustCompile(`^(cubes|views)\s*:\s*(#.*)?$`)
	// listItem is an item of a YAML list, with its indent and the rest of the line.
	listItem = regexp.MustCompile(`^(\s*)-\s+(.*)$`)
	// nameKey is the `name` key of a mapping, with a value that is a plain name of Cube.
	nameKey = regexp.MustCompile(`^name\s*:\s*['"]?([A-Za-z_][A-Za-z0-9_]*)['"]?\s*(#.*)?$`)
	// textArgument is a quoted text that is a plain name of Cube.
	textArgument = regexp.MustCompile(`['"]([A-Za-z_][A-Za-z0-9_]*)['"]`)
	// jsDeclaration is a call of `cube` or `view` with the name as a literal text.
	jsDeclaration = regexp.MustCompile("\\b(?:cube|view)\\s*\\(\\s*(['\"`])([A-Za-z_][A-Za-z0-9_]*)['\"`]")
)

// yamlDeclarations reads the names of the cubes and the views of a YAML model file. The names are
// the `name` keys of the items of the top level `cubes` and `views` lists. The arguments are the
// quoted texts of the Jinja expressions at the indent of these items, as a macro there can write
// a cube or a view.
//
// The read is on the text, so Jinja in the file does not stop it. A line of a Jinja statement
// (`{% ... %}`) or a comment does not end a list.
func yamlDeclarations(text string) ([]string, []string) {
	var declared, arguments []string
	inList := false
	// itemIndent is the indent of the items of the current list, or -1 before the first item.
	itemIndent := -1
	// inItem is true while the lines belong to an item whose name is not yet known.
	inItem := false
	// expression collects a Jinja expression at the indent of the items until it closes.
	var expression strings.Builder
	inExpression := false

	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if inExpression {
			expression.WriteString(" " + trimmed)
			if strings.Contains(trimmed, "}}") {
				inExpression = false
				arguments = append(arguments, quotedNames(expression.String())...)
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "{%") || strings.HasPrefix(trimmed, "{#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent == 0 && !strings.HasPrefix(trimmed, "-") && !strings.HasPrefix(trimmed, "{{") {
			inList = topLevelList.MatchString(trimmed)
			itemIndent, inItem = -1, false
			continue
		}
		if !inList {
			continue
		}
		if strings.HasPrefix(trimmed, "{{") && (itemIndent < 0 || indent <= itemIndent) {
			expression.Reset()
			expression.WriteString(trimmed)
			if strings.Contains(trimmed, "}}") {
				arguments = append(arguments, quotedNames(trimmed)...)
			} else {
				inExpression = true
			}
			continue
		}
		if item := listItem.FindStringSubmatch(line); item != nil {
			if itemIndent < 0 {
				itemIndent = len(item[1])
			}
			if len(item[1]) == itemIndent {
				inItem = true
				if name := nameKey.FindStringSubmatch(strings.TrimSpace(item[2])); name != nil {
					declared = append(declared, name[1])
					inItem = false
				}
				continue
			}
		}
		// The name of an item can come after its other keys, at the indent of the keys.
		if inItem && indent == itemIndent+2 {
			if name := nameKey.FindStringSubmatch(trimmed); name != nil {
				declared = append(declared, name[1])
				inItem = false
			}
		}
	}
	return declared, arguments
}

// jsDeclarations reads the names of the `cube` and `view` calls of a JavaScript model file.
func jsDeclarations(text string) []string {
	var names []string
	for _, match := range jsDeclaration.FindAllStringSubmatch(text, -1) {
		names = append(names, match[2])
	}
	return names
}

func quotedNames(expression string) []string {
	var names []string
	for _, match := range textArgument.FindAllStringSubmatch(expression, -1) {
		names = append(names, match[1])
	}
	return names
}

func unique(values []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			kept = append(kept, value)
		}
	}
	return kept
}
