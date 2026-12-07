package files

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"text/template"
)

var files = map[string]string{}
var templates = template.New("root")

// File reads the given file located relatively to the caller and expands its includes.
func File(path string) string {
	return AbsFile(absFromCaller(path))
}

// Template reads the given file located relatively to the caller and parses it.
func Template(path string, data interface{}) string {
	return AbsTemplate(absFromCaller(path), data)
}

// AbsFile reads the file located at the given absolute path and expands its {{include}} directives
// recursively. It panics if the file or one of its includes is missing.
func AbsFile(path string) string {
	file, err := rawFile(path)
	if err != nil {
		panic(err)
	}
	return processIncludes(file, path)
}

// AbsTemplate reads the file located at the given absolute path and parses it.
func AbsTemplate(path string, data interface{}) string {
	output := bytes.NewBuffer(nil)

	// Try to use existing template.
	tmpl := templates.Lookup(path)
	if tmpl == nil {
		tmpl = template.Must(template.New(path).Parse(AbsFile(path)))
	}

	if err := tmpl.Execute(output, data); err != nil {
		panic(err)
	}
	return output.String()
}

// Add adds a new file to the cache and tries to parse it.
// The file is expected to be gzipped then base64 encoded.
func Add(path string, base64File string) {
	clearFile := base64File
	decodedFile, err := base64.StdEncoding.DecodeString(base64File)
	if err == nil {
		gz, err := gzip.NewReader(bytes.NewBuffer(decodedFile))
		if err != nil {
			panic(err)
		}
		defer gz.Close()
		unzippedFile, err := io.ReadAll(gz)
		if err != nil {
			panic(err)
		}
		clearFile = string(unzippedFile)
	}

	// Store the raw file.
	files[path] = clearFile
}

// LoadAllTemplates expands the includes of all files and adds them to the template set.
func LoadAllTemplates() {
	for path, content := range files {
		template.Must(templates.New(path).Parse(processIncludes(content, path)))
	}
}

func absFromCaller(path string) string {
	_, f, _, ok := runtime.Caller(2)
	if !ok {
		return ""
	}
	abs, err := filepath.Abs(f)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s/%s", filepath.Dir(abs), path)
}

// includeRegex is the regex to find {{include "path"}} patterns.
var includeRegex = regexp.MustCompile(`{{\s*include\s*"([^"]+)"\s*}}`)

// processIncludes replaces all {{include "path"}} directives with the content of the referenced files,
// recursively. Relative paths resolve against the directory of the file holding the directive.
func processIncludes(content, basePath string) string {
	return includeRegex.ReplaceAllStringFunc(content, func(match string) string {
		submatches := includeRegex.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}

		includePath := submatches[1]
		if !filepath.IsAbs(includePath) {
			includePath = filepath.Join(filepath.Dir(basePath), includePath)
		}

		included, err := rawFile(includePath)
		if err != nil {
			panic(fmt.Errorf("forklift: %s includes %s: %w", basePath, includePath, err))
		}
		return processIncludes(included, includePath)
	})
}

// rawFile reads a file from the embedded map or the disk, without expanding its includes.
func rawFile(path string) (string, error) {
	if file, ok := files[path]; ok {
		return file, nil
	}
	file, err := os.ReadFile(path)
	return string(file), err
}
