package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"

	"golang.org/x/mod/module"
)

// nsgo-vendor.yaml sits in a directory of Go code an app copied into its own
// module by hand rather than with nsgo add, such as a library it forked. Only
// license notices read it: the directory and its subpackages get a section of
// their own, labeled with where the code came from, and the license policy
// applies to them as to any dependency. base, paths and excluded record how
// the copy was made so that it can be synced with its source; nsgo only
// validates them.
const vendorRecordName = "nsgo-vendor.yaml"

// vendorRecord is version 1 of nsgo-vendor.yaml.
type vendorRecord struct {
	Version       int               `yaml:"version"`
	Module        string            `yaml:"module"`
	ModuleVersion string            `yaml:"module_version"`
	Source        string            `yaml:"source"`   // where the copy was taken from when not the module's own repository, such as a fork
	Base          string            `yaml:"base"`     // the upstream commit Source branched from
	Paths         map[string]string `yaml:"paths"`    // module directory -> directory relative to the record
	Excluded      []string          `yaml:"excluded"` // module paths deliberately not copied
}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

func parseVendorRecord(data []byte) (*vendorRecord, error) {
	var r vendorRecord
	if err := decodeStrictYAML(data, &r); err != nil {
		return nil, err
	}
	if r.Version != 1 {
		return nil, fmt.Errorf("version: 1 is required")
	}
	if err := module.CheckPath(r.Module); err != nil {
		return nil, fmt.Errorf("invalid module %q: %w", r.Module, err)
	}
	if err := module.Check(r.Module, r.ModuleVersion); err != nil {
		return nil, fmt.Errorf("invalid module_version %q: %w", r.ModuleVersion, err)
	}
	if r.Source != "" {
		if err := module.CheckPath(r.Source); err != nil {
			return nil, fmt.Errorf("invalid source %q: %w", r.Source, err)
		}
	}
	if r.Base != "" && !commitPattern.MatchString(r.Base) {
		return nil, fmt.Errorf("invalid base %q: want a hexadecimal commit hash", r.Base)
	}
	for from, to := range r.Paths {
		if !localSlashPath(from) {
			return nil, fmt.Errorf("paths: invalid module path %q", from)
		}
		if to != "." && !localSlashPath(to) {
			return nil, fmt.Errorf("paths: invalid destination %q for %q", to, from)
		}
	}
	for _, p := range r.Excluded {
		if !localSlashPath(p) {
			return nil, fmt.Errorf("excluded: invalid path %q", p)
		}
	}
	return &r, nil
}

// localSlashPath reports whether p is a clean, local, slash-separated path.
func localSlashPath(p string) bool {
	return p != "" && p != "." && path.Clean(p) == p && filepath.IsLocal(filepath.FromSlash(p)) && filepath.ToSlash(filepath.FromSlash(p)) == p
}

// label is the notices heading of the code at importPath that r describes.
func (r *vendorRecord) label(importPath string) string {
	label := fmt.Sprintf("%s, copied from %s %s", importPath, r.Module, r.ModuleVersion)
	if r.Source != "" {
		label += " via " + r.Source
	}
	return label
}

// findEnclosingVendor returns the nearest directory from pkgDir up to, but not
// including, modRoot that holds nsgo-vendor.yaml, and its record. It returns
// "" when there is none, and an error for a record that does not parse.
func findEnclosingVendor(modRoot, pkgDir string) (string, *vendorRecord, error) {
	rel, err := filepath.Rel(modRoot, pkgDir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", nil, nil
	}
	for cur := pkgDir; cur != modRoot && cur != filepath.Dir(cur); cur = filepath.Dir(cur) {
		data, err := readRecordFile(cur, vendorRecordName)
		if err != nil {
			return "", nil, err
		}
		if data == nil {
			continue
		}
		r, err := parseVendorRecord(data)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", filepath.Join(cur, vendorRecordName), err)
		}
		return cur, r, nil
	}
	return "", nil, nil
}

// addVendoredLicensePackage adds pkg, which lies in the vendored directory
// dir of the main module, to the source of that directory.
func addVendoredLicensePackage(sources map[string]*licenseSource, pkg licensePackage, dir string, r *vendorRecord) {
	rel, _ := filepath.Rel(pkg.Module.Dir, dir)
	importPath := pkg.Module.Path + "/" + filepath.ToSlash(rel)
	source := sources[importPath]
	if source == nil {
		source = &licenseSource{name: importPath, label: r.label(importPath), root: dir, dirs: map[string]bool{dir: true}}
		sources[importPath] = source
	}
	source.addDirs(pkg.Dir)
	for _, file := range pkg.EmbedFiles {
		source.addDirs(filepath.Join(pkg.Dir, filepath.Dir(file)))
	}
}
