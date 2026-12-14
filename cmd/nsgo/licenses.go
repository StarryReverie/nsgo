package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	licenseclassifier "github.com/google/licenseclassifier/v2"
	"github.com/google/licenseclassifier/v2/assets"

	androidruntime "github.com/nsgo-dev/nsgo/internal/platform/android/runtime"
	projectcfg "github.com/nsgo-dev/nsgo/project"
)

const (
	noticesName       = "THIRD_PARTY_NOTICES.txt"
	noticesSourceName = "zz_nsgo_notices.go"
)

type licenseModule struct {
	Path, Version, Dir string
	Main               bool
	Replace            *licenseModule
}

type licensePackage struct {
	ImportPath, Dir, Root string
	DepOnly, Standard     bool
	Module                *licenseModule
	Imports               []string
	GoFiles               []string
	EmbedFiles            []string
	CgoFiles              []string
	Error                 *struct{ Err string }
}

type licenseDocument struct {
	filename string
	data     []byte
}

type licenseFile struct {
	path    string
	primary bool
}

type licenseInput struct {
	filename string
	primary  bool
	data     []byte
}

type licenseClassification struct {
	types    []string
	copyleft []string
	unknown  []string
	docs     []licenseDocument
}

type licenseSource struct {
	name, label, root string
	fallbackDir       string // Go distribution documents installed beside libexec
	firstParty        bool
	dirs              map[string]bool
	files             map[string]bool // explicit native license paths; true for primary texts
}

// spdxMIT0License is the SPDX MIT-0 ("MIT No Attribution") license body, which
// licenseclassifier/v2's embedded corpus omits.
const spdxMIT0License = `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

// sqlitePublicDomainLicense is SQLite's public-domain dedication from
// sqlite.org/copyright.html (SPDX blessing), which licenseclassifier/v2's
// embedded corpus omits alongside the older blessing and SQLite notices.
const sqlitePublicDomainLicense = `All of the code and documentation in SQLite has been dedicated to the public
domain by the authors. All code authors, and representatives of the companies
they work for, have signed affidavits dedicating their contributions to the
public domain and originals of those signed affidavits are stored in a firesafe
at the main offices of Hwaci. Anyone is free to copy, modify, publish, use,
compile, sell, or distribute the original SQLite code, either in source code
form or as a compiled binary, for any purpose, commercial or non-commercial,
and by any means.
`

var licenseClassifier = sync.OnceValues(newLicenseClassifier)

func newLicenseClassifier() (*licenseclassifier.Classifier, error) {
	c, err := assets.DefaultClassifier()
	if err != nil {
		return nil, err
	}
	c.AddContent("License", "MIT-0", "pristine.txt", []byte(spdxMIT0License))
	c.AddContent("License", "blessing", "sqlite-public-domain.txt", []byte(sqlitePublicDomainLicense))
	return c, nil
}

const licenseCacheVersion = "v3"

type licenseCacheEntry struct {
	once  sync.Once
	types []string
	err   error
}

// licenseMemCache deduplicates license classification across files and parallel targets
// within one nsgo invocation, keyed by the file content's SHA-256.
var licenseMemCache sync.Map // [32]byte -> *licenseCacheEntry

// classifyLicenseData returns the sorted unique SPDX/classifier license names detected in data,
// consulting the in-memory and on-disk content-addressed caches before initializing the classifier.
func classifyLicenseData(data []byte) ([]string, error) {
	sum := sha256.Sum256(data)
	v, _ := licenseMemCache.LoadOrStore(sum, &licenseCacheEntry{})
	entry := v.(*licenseCacheEntry)
	entry.once.Do(func() {
		if cached, ok := readLicenseCache(sum); ok {
			entry.types = cached
			return
		}
		classifier, err := licenseClassifier()
		if err != nil {
			entry.err = err
			return
		}
		found := map[string]bool{}
		for _, match := range classifier.Match(data).Matches {
			if match.MatchType == "License" {
				found[match.Name] = true
			}
		}
		entry.types = slices.Sorted(maps.Keys(found))
		writeLicenseCache(sum, entry.types)
	})
	return entry.types, entry.err
}

func licenseCachePath(sum [32]byte) (string, bool) {
	cacheDir, err := os.UserCacheDir()
	if err != nil || cacheDir == "" {
		return "", false
	}
	h := hex.EncodeToString(sum[:])
	return filepath.Join(cacheDir, "nsgo", "license-cache", licenseCacheVersion, h[:2], h+".json"), true
}

func readLicenseCache(sum [32]byte) ([]string, bool) {
	path, ok := licenseCachePath(sum)
	if !ok {
		return nil, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var types []string
	if err := json.Unmarshal(raw, &types); err != nil {
		return nil, false
	}
	return types, true
}

func writeLicenseCache(sum [32]byte, types []string) {
	path, ok := licenseCachePath(sum)
	if !ok {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	if types == nil {
		types = []string{}
	}
	raw, err := json.Marshal(types)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
	}
}

// collectLicenseNotices sets the notices for the packages and native libraries the target links and reports whether the app also links core.
func (p *project) collectLicenseNotices(ctx context.Context, target string, env, tags, flags []string, overlay string) (bool, error) {
	return p.collectLicenseNoticesWith(ctx, target, env, tags, flags, overlay, nil)
}

// collectLicenseNoticesWith is collectLicenseNotices reusing prelisted packages for the primary architecture when provided.
func (p *project) collectLicenseNoticesWith(ctx context.Context, target string, env, tags, flags []string, overlay string, prelisted []licensePackage) (bool, error) {
	sources := map[string]*licenseSource{}
	p.nativeLibraries = map[string][]nativeLibrary{}
	p.nativeLinuxDeps = map[string][]nativeLinuxDeps{}
	var hasCore bool
	architectures := p.noticeArchitectures
	if len(architectures) == 0 {
		architectures = []string{""}
	}
	primaryArch := lastEnvValue(env, "GOARCH")
	for _, arch := range architectures {
		targetEnv, archTarget := slices.Clone(env), target
		if arch != "" {
			// The bundle's other architectures are its target's OS's.
			targetEnv = append(targetEnv, "GOARCH="+arch)
			archTarget = target[:strings.LastIndex(target, "_")+1] + goArchName(arch)
		}
		var core bool
		var err error
		if prelisted != nil && (arch == "" || arch == primaryArch) {
			core, err = p.applyLicensePackages(archTarget, prelisted, sources)
		} else {
			core, err = p.listLicenseSources(ctx, archTarget, targetEnv, tags, flags, overlay, sources)
		}
		if err != nil {
			return false, err
		}
		hasCore = hasCore || core
	}
	notices, err := p.renderLicenseNotices(ctx, sources, env)
	if err != nil {
		return false, err
	}
	p.thirdPartyNotices = notices
	return hasCore, nil
}

// listLicensePackages runs go list -deps with goCmd in dir using fullEnv, tags, flags and overlay over pkgs, returning the decoded packages.
func listLicensePackages(ctx context.Context, goCmd, dir string, fullEnv, tags, flags []string, overlay string, pkgs []string) ([]licensePackage, error) {
	return listLinkedPackages(ctx, goCmd, dir, fullEnv, tags, flags, overlay, pkgs,
		"ImportPath,Dir,Root,DepOnly,Standard,Module,Imports,GoFiles,EmbedFiles,Error", "for license notices")
}

func listLinkedPackages(ctx context.Context, goCmd, dir string, fullEnv, tags, flags []string, overlay string, pkgs []string, fields, purpose string) ([]licensePackage, error) {
	args := append([]string{"list", "-deps", "-json=" + fields}, flags...)
	args = append(args, tagsArgs(tags)...)
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	cmd := exec.CommandContext(ctx, goCmd, append(args, pkgs...)...)
	cmd.Dir = dir
	cmd.Env = fullEnv
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list linked packages %s: %w\n%s", purpose, err, strings.TrimSpace(stderr.String()))
	}
	var listed []licensePackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg licensePackage
		if err := dec.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				return listed, nil
			}
			return nil, fmt.Errorf("decode linked packages %s: %w", purpose, err)
		}
		listed = append(listed, pkg)
	}
}

func (p *project) listLicenseSources(ctx context.Context, target string, env, tags, flags []string, overlay string, sources map[string]*licenseSource) (bool, error) {
	listFlags := slices.Clone(flags)
	if p.testBinary {
		listFlags = append(listFlags, "-test")
	}
	pkgs, err := listLicensePackages(ctx, "go", p.Dir, append(os.Environ(), env...), tags, listFlags, overlay, []string{"."})
	if err != nil {
		return false, err
	}
	return p.applyLicensePackages(target, pkgs, sources)
}

func (p *project) applyLicensePackages(target string, pkgs []licensePackage, sources map[string]*licenseSource) (bool, error) {
	var hasCore bool
	for _, pkg := range pkgs {
		if pkg.Standard {
			addGoLicensePackage(sources, pkg)
			continue
		}
		if pkg.Module == nil {
			continue
		}
		if pkg.ImportPath == nsgoModule+"/core" {
			hasCore = true
		}
		var vendorDir string
		var vendor *vendorRecord
		if pkg.Module.Main {
			var err error
			if vendorDir, vendor, err = findEnclosingVendor(pkg.Module.Dir, pkg.Dir); err != nil {
				return false, err
			}
		}
		if vendor != nil {
			addVendoredLicensePackage(sources, pkg, vendorDir, vendor)
		} else {
			addLicensePackage(sources, pkg)
		}
		if err := p.addPackageNatives(pkg, nativeTarget(target), sources); err != nil {
			return false, err
		}
	}
	return hasCore, nil
}

func addGoLicensePackage(sources map[string]*licenseSource, pkg licensePackage) {
	root := pkg.Root
	vendored := strings.HasPrefix(pkg.ImportPath, "vendor/")
	if vendored {
		// go list reports a vendored standard package's Root as empty under
		// -mod=vendor, and otherwise as the app's own copy of its module.
		root = strings.TrimSuffix(pkg.Dir, filepath.FromSlash("/src/"+pkg.ImportPath))
	}
	if root == "" {
		return
	}
	source := sources["Go"]
	if source == nil {
		label := "Go runtime and standard library"
		if version, err := os.ReadFile(filepath.Join(root, "VERSION")); err == nil {
			line, _, _ := strings.Cut(string(version), "\n")
			label += " (" + line + ")"
		}
		source = &licenseSource{name: "Go", label: label, root: root, dirs: map[string]bool{root: true}}
		// Homebrew can install distribution documents beside libexec. Accept
		// that fallback without changing the root of vendored package paths.
		if filepath.Base(root) == "libexec" {
			parent := filepath.Dir(root)
			if data, err := os.ReadFile(filepath.Join(parent, "LICENSE")); err == nil && bytes.Contains(data, []byte("The Go Authors")) {
				source.fallbackDir = parent
			}
		}
		sources["Go"] = source
	}
	if vendored {
		source.addDirs(pkg.Dir)
	}
}

func addLicensePackage(sources map[string]*licenseSource, pkg licensePackage) {
	addLicensePackageWith(sources, pkg, true)
}

func addLicensePackageWith(sources map[string]*licenseSource, pkg licensePackage, rootFirstParty bool) {
	module := pkg.Module
	if module.Main {
		if copyDir, rec, ok := findEnclosingCopy(module.Dir, pkg.Dir); ok {
			relPath, err := filepath.Rel(module.Dir, copyDir)
			if err == nil && filepath.IsLocal(relPath) && relPath != "." {
				copyImport := module.Path + "/" + filepath.ToSlash(relPath)
				source := sources[copyImport]
				if source == nil {
					label := fmt.Sprintf("%s, copied from %s %s", copyImport, rec.Module, rec.ModuleVersion)
					source = &licenseSource{
						name:       copyImport,
						label:      label,
						root:       copyDir,
						firstParty: true,
						dirs:       map[string]bool{copyDir: true},
					}
					sources[copyImport] = source
				}
				source.addDirs(pkg.Dir)
				for _, file := range pkg.EmbedFiles {
					source.addDirs(filepath.Join(pkg.Dir, filepath.Dir(file)))
				}
				for _, f := range rec.Files {
					if _, include := isLicenseDocument(filepath.Base(f)); include {
						source.addDirs(filepath.Join(copyDir, filepath.Dir(filepath.FromSlash(f))))
					}
				}
				return
			}
		}
	}
	source := sources[module.Path]
	if source == nil {
		label, root := moduleLabel(module), module.Dir
		if module.Replace != nil {
			root = module.Replace.Dir
			if module.Replace.Version == "" {
				label += " (local replacement)"
			} else {
				label += " => " + moduleLabel(module.Replace)
			}
		}
		rel, relErr := filepath.Rel(root, pkg.Dir)
		if root == "" || relErr != nil || !filepath.IsLocal(rel) {
			// A vendored package can still report its original replacement's Module.Dir. Its selected files and notices belong to vendor.
			root = pkg.Dir
			if rel, ok := strings.CutPrefix(pkg.ImportPath, module.Path+"/"); ok {
				for range strings.SplitSeq(rel, "/") {
					root = filepath.Dir(root)
				}
			}
		}
		source = &licenseSource{name: module.Path, label: label, root: root, dirs: map[string]bool{root: true}}
		sources[module.Path] = source
	}
	source.firstParty = source.firstParty || module.Main || (rootFirstParty && !pkg.DepOnly)
	source.addDirs(pkg.Dir)
	for _, file := range pkg.EmbedFiles {
		source.addDirs(filepath.Join(pkg.Dir, filepath.Dir(file)))
	}
}

func moduleLabel(module *licenseModule) string {
	if module.Version == "" {
		return module.Path
	}
	return module.Path + " " + module.Version
}

func (source *licenseSource) addDirs(dir string) {
	rel, err := filepath.Rel(source.root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	for dir != source.root && !source.dirs[dir] {
		source.dirs[dir] = true
		dir = filepath.Dir(dir)
	}
}

// classifyLicenseSource reads and classifies every license document of source with the build's classifier.
func classifyLicenseSource(source *licenseSource) (licenseClassification, error) {
	files, err := source.licenseFiles()
	if err != nil {
		return licenseClassification{}, fmt.Errorf("read licenses for %s: %w", source.name, err)
	}
	inputs := make([]licenseInput, 0, len(files))
	for _, filename := range slices.Sorted(maps.Keys(files)) {
		file := files[filename]
		data, err := os.ReadFile(file.path)
		if err != nil {
			return licenseClassification{}, fmt.Errorf("read license for %s: %w", source.name, err)
		}
		inputs = append(inputs, licenseInput{filename: filename, primary: file.primary, data: data})
	}
	return classifyLicenseInputs(inputs)
}

// classifyLicenseInputs classifies a module's collected license documents.
// Hyphen-suffixed companion files such as LICENSE-LOGO that contain only a
// short non-license attribution or asset URL are kept in the notices without
// failing the module once at least one primary license file classifies.
func classifyLicenseInputs(inputs []licenseInput) (licenseClassification, error) {
	types := map[string]bool{}
	var result licenseClassification
	var hasClassifiedPrimary bool
	var nonLicenseCompanions []string
	for _, input := range inputs {
		matched, err := classifyLicenseData(input.data)
		if err != nil {
			return licenseClassification{}, err
		}
		for _, name := range matched {
			types[name] = true
		}
		if input.primary {
			if len(matched) > 0 {
				hasClassifiedPrimary = true
			} else if isCompanionLicenseDocument(path.Base(input.filename)) && isNonLicenseCompanionText(input.data) {
				nonLicenseCompanions = append(nonLicenseCompanions, input.filename)
			} else {
				result.unknown = append(result.unknown, input.filename)
			}
		}
		result.docs = append(result.docs, licenseDocument{filename: input.filename, data: input.data})
	}
	if !hasClassifiedPrimary && len(nonLicenseCompanions) > 0 {
		result.unknown = append(result.unknown, nonLicenseCompanions...)
		slices.Sort(result.unknown)
	}
	result.types = slices.Sorted(maps.Keys(types))
	for _, id := range result.types {
		if copyleftLicense(id) {
			result.copyleft = append(result.copyleft, id)
		}
	}
	return result, nil
}

func (p *project) renderLicenseNotices(ctx context.Context, sources map[string]*licenseSource, env []string) (string, error) {
	var out strings.Builder
	out.WriteString("Third-party license notices\n")
	for _, setting := range env {
		switch setting {
		case "GOOS=android":
			if sources[nsgoModule] != nil {
				out.WriteString("NSGo's license below covers its own Android Java classes.\n")
				if !p.buildEmbed {
					notices, err := androidReviewNotices(androidruntime.ClassesJar)
					if err != nil {
						return "", err
					}
					out.WriteString(notices)
				}
			}
		case "GOOS=js":
			out.WriteString("The Go license below covers wasm_exec.js.\n")
			if sources[nsgoModule] != nil {
				out.WriteString("NSGo's license covers its bundled JavaScript runtime.\n")
			}
		}
	}
	names := slices.Sorted(maps.Keys(sources))
	classifiedAll := make([]licenseClassification, len(names))
	errs := make([]error, len(names))
	if len(names) > 1 {
		var wg sync.WaitGroup
		for i, name := range names {
			source := sources[name]
			wg.Go(func() {
				classifiedAll[i], errs[i] = classifyLicenseSource(source)
			})
		}
		wg.Wait()
	} else if len(names) == 1 {
		classifiedAll[0], errs[0] = classifyLicenseSource(sources[names[0]])
	}
	var violations []error
	for i, name := range names {
		if errs[i] != nil {
			return "", errs[i]
		}
		source := sources[name]
		classified := classifiedAll[i]
		var section strings.Builder
		section.WriteString("\n" + source.label + "\n" + strings.Repeat("-", len(source.label)) + "\n")
		for _, doc := range classified.docs {
			fmt.Fprintf(&section, "\n%s\n\n", doc.filename)
			section.Write(doc.data)
			if !bytes.HasSuffix(doc.data, []byte("\n")) {
				section.WriteByte('\n')
			}
		}
		if source.firstParty && len(classified.docs) == 0 {
			continue
		}
		if !source.firstParty && (len(classified.types) == 0 || len(classified.unknown) > 0) {
			reason := "has no recognized license text"
			if len(classified.unknown) > 0 {
				reason = "has unrecognized license text in " + strings.Join(classified.unknown, ", ")
			}
			if err := reportLicense(ctx, p.Licenses, source.name, "unknown", reason); err != nil {
				violations = append(violations, err)
			}
			section.WriteString("License identification incomplete.\n")
		}
		if len(classified.copyleft) > 0 && !source.firstParty {
			if err := reportLicense(ctx, p.Licenses, source.name, "copyleft", "has copyleft license text ("+strings.Join(classified.copyleft, ", ")+")"); err != nil {
				violations = append(violations, err)
			}
		}
		out.WriteString(section.String())
	}
	extra, err := p.renderExtraNotices()
	if err != nil {
		return "", err
	}
	out.WriteString(extra)
	return out.String(), errors.Join(violations...)
}

// renderExtraNotices formats the non-Go asset notices declared under
// licenses.notices in nsgo.yaml, deduplicating identical rendered blocks while
// preserving their declared order.
func (p *project) renderExtraNotices() (string, error) {
	if len(p.Licenses.Notices) == 0 {
		return "", nil
	}
	var out strings.Builder
	seen := map[string]bool{}
	for i, notice := range p.Licenses.Notices {
		if notice.Path != "" && p.Dir == "" {
			return "", fmt.Errorf("licenses.notices[%d]: path %q requires a project directory", i, notice.Path)
		}
		resolved, err := projectcfg.ValidateLicenseNotice(p.Dir, notice)
		if err != nil {
			return "", fmt.Errorf("licenses.notices[%d]: %w", i, err)
		}
		var fileData []byte
		if resolved != "" {
			fileData, err = os.ReadFile(resolved)
			if err != nil {
				return "", fmt.Errorf("licenses.notices[%d]: read %q: %w", i, notice.Path, err)
			}
		}
		block := formatExtraNotice(notice, fileData)
		if block == "" || seen[block] {
			continue
		}
		seen[block] = true
		out.WriteString(block)
	}
	return out.String(), nil
}

func formatExtraNotice(notice licenseNotice, fileData []byte) string {
	name := strings.TrimSpace(notice.Name)
	if name == "" {
		if len(fileData) == 0 {
			return ""
		}
		var b strings.Builder
		b.WriteByte('\n')
		b.Write(fileData)
		if !bytes.HasSuffix(fileData, []byte("\n")) {
			b.WriteByte('\n')
		}
		return b.String()
	}
	var b strings.Builder
	b.WriteByte('\n')
	b.WriteString(name)
	b.WriteByte('\n')
	b.WriteString(strings.Repeat("-", utf8.RuneCountInString(name)))
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "License: %s\n", strings.TrimSpace(notice.License))
	if author := strings.TrimSpace(notice.Author); author != "" {
		fmt.Fprintf(&b, "Author: %s\n", author)
	}
	if source := strings.TrimSpace(notice.Source); source != "" {
		fmt.Fprintf(&b, "Source: %s\n", source)
	}
	if text := notice.Text; strings.TrimSpace(text) != "" {
		b.WriteByte('\n')
		b.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			b.WriteByte('\n')
		}
	}
	if len(fileData) > 0 {
		b.WriteByte('\n')
		b.Write(fileData)
		if !bytes.HasSuffix(fileData, []byte("\n")) {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// licenseFiles merges discovered notices and explicit native-license paths.
func (source *licenseSource) licenseFiles() (map[string]licenseFile, error) {
	files := make(map[string]licenseFile, len(source.files))
	addDir := func(dir, rel string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			primary, include := isLicenseDocument(entry.Name())
			if !entry.IsDir() && include {
				name := filepath.ToSlash(filepath.Join(rel, entry.Name()))
				files[name] = licenseFile{path: filepath.Join(dir, entry.Name()), primary: primary}
			}
		}
		return nil
	}
	if source.fallbackDir != "" {
		if err := addDir(source.fallbackDir, "."); err != nil {
			return nil, err
		}
	}
	for path, primary := range source.files {
		rel, _ := filepath.Rel(source.root, path)
		files[filepath.ToSlash(rel)] = licenseFile{path: path, primary: primary}
	}
	for _, dir := range slices.Sorted(maps.Keys(source.dirs)) {
		rel, _ := filepath.Rel(source.root, dir)
		if err := addDir(dir, rel); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func isLicenseDocument(name string) (primary, include bool) {
	name = strings.ToUpper(name)
	prefix, _, _ := strings.Cut(name, ".")
	prefix, _, _ = strings.Cut(prefix, "-")
	switch prefix {
	case "LICENSE", "LICENCE", "COPYING", "UNLICENSE", "OFL":
		return true, true
	case "NOTICE", "NOTICES", "COPYRIGHT", "PATENTS":
		return false, true
	}
	return false, false
}

// isCompanionLicenseDocument reports whether name is a hyphen-suffixed
// companion license filename (such as LICENSE-LOGO or COPYING-ICON.txt)
// rather than a main LICENSE/COPYING file.
func isCompanionLicenseDocument(name string) bool {
	primary, include := isLicenseDocument(name)
	if !primary || !include {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	_, suffix, hasDash := strings.Cut(stem, "-")
	return hasDash && suffix != ""
}

// isNonLicenseCompanionText reports whether data is a short non-license
// companion reference (such as a bare asset URL or brief attribution line like
// modernc.org/memory's LICENSE-LOGO) rather than custom license text.
func isNonLicenseCompanionText(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	text := strings.TrimSpace(string(data))
	if text == "" || len(text) > 512 || containsLicenseKeyword(text) {
		return false
	}
	nonEmpty := 0
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		nonEmpty++
		if nonEmpty > 5 || !isNonLicenseAttributionLine(line) {
			return false
		}
	}
	return nonEmpty > 0
}

func isNonLicenseAttributionLine(line string) bool {
	trimmed := strings.TrimPrefix(strings.TrimSuffix(line, ">"), "<")
	if isHTTPURL(trimmed) {
		return true
	}
	if strings.HasPrefix(line, "[") && strings.HasSuffix(line, ")") {
		if mid := strings.Index(line, "]("); mid > 1 && isHTTPURL(line[mid+2:len(line)-1]) {
			return true
		}
	}
	if label, val, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(val) != "" {
		switch strings.ToLower(strings.TrimSpace(label)) {
		case "logo", "icon", "image", "artwork", "banner", "favicon", "avatar",
			"photo", "picture", "graphic", "asset",
			"source", "url", "origin", "credit", "credits", "attribution",
			"author", "authors", "creator", "designer", "artist",
			"from", "via", "file",
			"logo source", "image source", "icon source":
			return len(strings.Fields(val)) <= 12
		}
	}
	var hasURL, hasCreditPrep bool
	nonURLWords := 0
	for field := range strings.FieldsSeq(line) {
		cand := strings.Trim(field, "()[]<>.,;\"'")
		if isHTTPURL(cand) {
			hasURL = true
			continue
		}
		nonURLWords++
		switch strings.ToLower(strings.Trim(field, ":,;")) {
		case "by", "from", "via":
			hasCreditPrep = true
		}
	}
	return hasURL && hasCreditPrep && nonURLWords <= 8
}

func isHTTPURL(s string) bool {
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func containsLicenseKeyword(text string) bool {
	for _, token := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		switch token {
		case "license", "licenses", "licensed", "licensing",
			"licence", "licences", "licenced", "licencing",
			"copyright", "copying", "copyleft",
			"permission", "permissions", "permitted", "permit",
			"prohibit", "prohibited", "prohibits",
			"restrict", "restricted", "restriction", "restrictions",
			"redistribute", "redistribution", "distribute", "distribution",
			"modify", "modified", "modification", "modifications", "derivative",
			"warranty", "warranties", "liability", "liable", "damages", "disclaimer", "disclaims",
			"proprietary", "commercial", "noncommercial", "evaluation",
			"rights", "reserved", "terms", "conditions", "agreement", "eula", "legal",
			"patent", "patents", "trademark", "trademarks",
			"grant", "granted", "grants", "waive", "waiver",
			"gpl", "agpl", "lgpl", "mpl", "cddl", "epl", "sspl", "spdx",
			"forbidden", "unauthorized", "royalty", "fee", "fees",
			"software", "sell", "pay", "paying", "purchase",
			"shall", "must", "without":
			return true
		}
	}
	return false
}

func copyleftLicense(id string) bool {
	family, _, _ := strings.Cut(id, "-")
	switch family {
	case "AGPL", "APSL", "CDDL", "CPL", "EPL", "EUPL", "GPL", "LGPL", "MPL", "OSL", "SSPL":
		return true
	}
	return false
}

func reportLicense(ctx context.Context, policy licensePolicy, module, kind, reason string) error {
	if slices.Contains(policy.Allow, module) {
		return nil
	}
	if kind == "unknown" && policy.Unknown != "warn" || kind == "copyleft" && policy.Copyleft == "error" {
		return fmt.Errorf("%s %s; set licenses.%s to warn or add the module to licenses.allow", module, reason, kind)
	}
	warnIn(ctx, "%s %s", module, reason)
	return nil
}

// androidReviewNotices reads the SDK notices kept with the rebuilt runtime. Older committed runtimes have no SDK and therefore no notice entry.
func androidReviewNotices(data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("Android runtime notices: %w", err)
	}
	for _, file := range z.File {
		if file.Name != "META-INF/nsgo-play-review-NOTICE.txt" {
			continue
		}
		r, err := file.Open()
		if err != nil {
			return "", err
		}
		defer r.Close()
		text, err := io.ReadAll(r)
		return "\n" + string(text) + "\n", err
	}
	return "", nil
}
