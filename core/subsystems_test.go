package core

import (
	"go/parser"
	gotoken "go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// coreSubsystem names one of the seven logical subsystems inside package core
// (docs/architecture/layers.md, Inside core).
type coreSubsystem string

const (
	subScheduler  coreSubsystem = "scheduler"
	subReactive   coreSubsystem = "reactive"
	subLifecycle  coreSubsystem = "lifecycle"
	subText       coreSubsystem = "text"
	subLayout     coreSubsystem = "layout"
	subReconciler coreSubsystem = "reconciler"
	subServices   coreSubsystem = "services"
)

var allCoreSubsystems = []coreSubsystem{
	subScheduler,
	subReactive,
	subLifecycle,
	subText,
	subLayout,
	subReconciler,
	subServices,
}

// coreSubsystemDeps declares the allowed logical dependency DAG among core's
// seven subsystems. Dependencies point strictly downward in topological order.
var coreSubsystemDeps = map[coreSubsystem][]coreSubsystem{
	subScheduler:  nil,
	subReactive:   {subScheduler},
	subLifecycle:  {subReactive, subScheduler},
	subText:       {subReactive},
	subLayout:     {subReactive, subText},
	subReconciler: {subReactive, subScheduler, subLifecycle, subLayout, subText},
	subServices:   {subReactive, subScheduler, subLifecycle, subReconciler},
}

// coreSubsystemAllowedImports declares the module-internal packages that files
// belonging to each subsystem may import. Cross-cutting protocol packages
// (internal/driver) sit below all subsystems; subsystem-specific packages such
// as internal/layout, internal/shader*, internal/crashreport, and core/internal/*
// are restricted to their owning and permitted downstream subsystems.
var coreSubsystemAllowedImports = map[coreSubsystem][]string{
	subScheduler: {
		"core/internal/scheduler",
		"internal/driver",
	},
	subReactive: {
		"core/internal/parse",
		"core/internal/scheduler",
		"internal/devtools",
		"internal/driver",
	},
	subLifecycle: {
		"internal/crashreport",
		"internal/driver",
		"internal/logging",
	},
	subText: {
		"core/internal/text",
		"internal/driver",
		"internal/layout",
	},
	subLayout: {
		"core/internal/parse",
		"internal/colorspace",
		"internal/devtools",
		"internal/driver",
		"internal/layout",
		"internal/logging",
	},
	subReconciler: {
		"core/internal/scroll",
		"core/internal/text",
		"internal/devtools",
		"internal/driver",
		"internal/layout",
		"internal/logging",
	},
	subServices: {
		"internal/automation",
		"internal/devtools",
		"internal/driver",
		"internal/logging",
		"internal/platform/svgdecode",
		"internal/processstart",
		"internal/shader",
		"internal/shader/wgsl",
		"internal/shaderir",
	},
}

// coreInternalSubsystem maps each extracted package under core/internal/ to
// its owning logical subsystem.
var coreInternalSubsystem = map[string]coreSubsystem{
	"core/internal/parse":     subLayout,
	"core/internal/scheduler": subScheduler,
	"core/internal/scroll":    subReconciler,
	"core/internal/text":      subText,
}

// coreFileSubsystem assigns every non-test Go source file in core/ to exactly
// one of the seven logical subsystems so new files and cross-subsystem imports
// are machine-checked on every test run.
var coreFileSubsystem = map[string]coreSubsystem{
	// scheduler: clock, frame cadence, work attribution, deferred scheduling, view pacing.
	"clock.go":    subScheduler,
	"deferred.go": subScheduler,
	"frame.go":    subScheduler,
	"pace.go":     subScheduler,
	"work.go":     subScheduler,

	// reactive: signals, memos, effects, reactive ownership, causal tracing, collections.
	"async.go":          subReactive,
	"causal_dev.go":     subReactive,
	"causal_release.go": subReactive,
	"causes.go":         subReactive,
	"collection.go":     subReactive,
	"devkeep_off.go":    subReactive,
	"devkeep_on.go":     subReactive,
	"doc.go":            subReactive,
	"errors.go":         subReactive,
	"flow.go":           subReactive,
	"from.go":           subReactive,
	"reactive.go":       subReactive,
	"shared.go":         subReactive,
	"watch.go":          subReactive,

	// lifecycle: explicit resource lifetime, goroutine ownership, multi-window surfaces, app/host lifecycle.
	"app.go":                 subLifecycle,
	"beyondwindow.go":        subLifecycle,
	"crashreport.go":         subLifecycle,
	"env.go":                 subLifecycle,
	"envinset.go":            subLifecycle,
	"holder.go":              subLifecycle,
	"host.go":                subLifecycle,
	"memorypressure.go":      subLifecycle,
	"ownership_checked.go":   subLifecycle,
	"ownership_dev.go":       subLifecycle,
	"ownership_release.go":   subLifecycle,
	"ownership_testbuild.go": subLifecycle,
	"persisted.go":           subLifecycle,
	"pip.go":                 subLifecycle,
	"quit.go":                subLifecycle,
	"resource.go":            subLifecycle,
	"statusbar.go":           subLifecycle,
	"suspense.go":            subLifecycle,
	"tabbar.go":              subLifecycle,
	"window.go":              subLifecycle,

	// text: text nodes, spans, attachment fitting, selection geometry & serialization.
	"selection_format.go":     subText,
	"selection_format_off.go": subText,
	"selection_format_on.go":  subText,
	"selection_text.go":       subText,
	"text.go":                 subText,
	"textfit.go":              subText,

	// layout: styles, themes, Tailwind/CSS/selectors, grid templates, layout engine adapter, layout audit.
	"audit.go":                subLayout,
	"classes.go":              subLayout,
	"classrelations.go":       subLayout,
	"classselector.go":        subLayout,
	"dynamiccolors.go":        subLayout,
	"systemaccent.go":         subLayout,
	"css.go":                  subLayout,
	"cursor_off.go":           subLayout,
	"cursor_on.go":            subLayout,
	"dev_geometry.go":         subLayout,
	"devdrawn.go":             subLayout,
	"edge.go":                 subLayout,
	"effects.go":              subLayout,
	"grid.go":                 subLayout,
	"highlights.go":           subLayout,
	"interaction_look.go":     subLayout,
	"layout.go":               subLayout,
	"selector.go":             subLayout,
	"style.go":                subLayout,
	"style_cache.go":          subLayout,
	"tailwind.go":             subLayout,
	"tailwind_extend.go":      subLayout,
	"tailwind_off.go":         subLayout,
	"tailwind_on.go":          subLayout,
	"tailwind_palette.go":     subLayout,
	"tailwind_palette_off.go": subLayout,
	"tailwind_theme.go":       subLayout,
	"tailwind_utilities.go":   subLayout,
	"colorscheme.go":          subLayout,
	"theme.go":                subLayout,
	"transform.go":            subLayout,

	// reconciler: shadow tree, commit pipeline, elements, hoisting, lists, scroll, navigation, input/hit/focus.
	"accessibility.go":          subReconciler,
	"accessory.go":              subReconciler,
	"animated.go":               subReconciler,
	"commit.go":                 subReconciler,
	"element.go":                subReconciler,
	"focus.go":                  subReconciler,
	"follow.go":                 subReconciler,
	"history.go":                subReconciler,
	"hit.go":                    subReconciler,
	"hoist.go":                  subReconciler,
	"input.go":                  subReconciler,
	"keys.go":                   subReconciler,
	"labels.go":                 subReconciler,
	"list.go":                   subReconciler,
	"liststate.go":              subReconciler,
	"motion.go":                 subReconciler,
	"nav.go":                    subReconciler,
	"ops.go":                    subReconciler,
	"overlay.go":                subReconciler,
	"platformprops.go":          subReconciler,
	"pointer.go":                subReconciler,
	"pointerlock.go":            subReconciler,
	"remount.go":                subReconciler,
	"render.go":                 subReconciler,
	"reveal.go":                 subReconciler,
	"scroll.go":                 subReconciler,
	"scrollanchor.go":           subReconciler,
	"scrollbars.go":             subReconciler,
	"scrolltarget.go":           subReconciler,
	"suggest.go":                subReconciler,
	"tooltip.go":                subReconciler,
	"touch.go":                  subReconciler,
	"tree.go":                   subReconciler,
	"twins.go":                  subReconciler,
	"validate_batch_checked.go": subReconciler,
	"validate_batch_release.go": subReconciler,

	// services: system services, media, shaders/canvas/GPU, storage, auth, devtools/automation.
	"access.go":             subServices,
	"agerange.go":           subServices,
	"appclip.go":            subServices,
	"applesignin.go":        subServices,
	"appurl.go":             subServices,
	"assetpacks.go":         subServices,
	"assets.go":             subServices,
	"attest.go":             subServices,
	"audio.go":              subServices,
	"audiooutput.go":        subServices,
	"audioplayback.go":      subServices,
	"authsession.go":        subServices,
	"automationtool.go":     subServices,
	"automationtool_off.go": subServices,
	"automationtool_on.go":  subServices,
	"awake.go":              subServices,
	"background.go":         subServices,
	"battery.go":            subServices,
	"biometric.go":          subServices,
	"camerapreview.go":      subServices,
	"canvas.go":             subServices,
	"capture.go":            subServices,
	"clipboard.go":          subServices,
	"cloud.go":              subServices,
	"datasync.go":           subServices,
	"desktop.go":            subServices,
	"devfetch.go":           subServices,
	"devtools.go":           subServices,
	"discovery.go":          subServices,
	"diskspace.go":          subServices,
	"download.go":           subServices,
	"nativeruntime.go":      subServices,
	"features.go":           subServices,
	"fileurl.go":            subServices,
	"gameservices.go":       subServices,
	"gpu.go":                subServices,
	"haptics.go":            subServices,
	"icon.go":               subServices,
	"image.go":              subServices,
	"imagedecode.go":        subServices,
	"miniprogramapi.go":     subServices,
	"miniprogramsignin.go":  subServices,
	"native.go":             subServices,
	"svgraster.go":          subServices,
	"network.go":            subServices,
	"notices.go":            subServices,
	"notifications.go":      subServices,
	"nowplaying.go":         subServices,
	"offscreen.go":          subServices,
	"orientation.go":        subServices,
	"pagehead.go":           subServices,
	"peers.go":              subServices,
	"permissions.go":        subServices,
	"presence.go":           subServices,
	"processstart.go":       subServices,
	"purchases.go":          subServices,
	"scan.go":               subServices,
	"search.go":             subServices,
	"secrets.go":            subServices,
	"sensorext.go":          subServices,
	"sensors.go":            subServices,
	"services.go":           subServices,
	"shader.go":             subServices,
	"shader_ir.go":          subServices,
	"shader_kage.go":        subServices,
	"shader_kage_off.go":    subServices,
	"shader_nocompile.go":   subServices,
	"shader_wgsl.go":        subServices,
	"shadereffect.go":       subServices,
	"shortcuts.go":          subServices,
	"speak.go":              subServices,
	"speech.go":             subServices,
	"storage.go":            subServices,
	"systemfonts.go":        subServices,
	"systemgestures.go":     subServices,
	"systemswitch.go":       subServices,
	"taskprogress.go":       subServices,
	"updater.go":            subServices,
	"updates.go":            subServices,
	"userdirs.go":           subServices,
	"video.go":              subServices,
	"videoframe.go":         subServices,
	"webcookie.go":          subServices,
	"webscheme.go":          subServices,
	"webview.go":            subServices,
}

func TestCoreSubsystemDAG(t *testing.T) {
	known := make(map[coreSubsystem]bool, len(allCoreSubsystems))
	for _, s := range allCoreSubsystems {
		known[s] = true
		if _, ok := coreSubsystemDeps[s]; !ok {
			t.Errorf("subsystem %q missing from coreSubsystemDeps", s)
		}
		if _, ok := coreSubsystemAllowedImports[s]; !ok {
			t.Errorf("subsystem %q missing from coreSubsystemAllowedImports", s)
		}
	}
	for s, deps := range coreSubsystemDeps {
		if !known[s] {
			t.Errorf("unknown subsystem %q in coreSubsystemDeps", s)
		}
		for _, dep := range deps {
			if !known[dep] {
				t.Errorf("subsystem %q depends on unknown subsystem %q", s, dep)
			}
		}
	}

	// Verify strict acyclicity (0=unvisited, 1=visiting, 2=done).
	state := map[coreSubsystem]int{}
	var visit func(s coreSubsystem, path []string)
	visit = func(s coreSubsystem, path []string) {
		state[s] = 1
		path = append(path, string(s))
		for _, dep := range coreSubsystemDeps[s] {
			switch state[dep] {
			case 1:
				t.Errorf("core subsystem dependency cycle: %s -> %s", strings.Join(path, " -> "), dep)
			case 0:
				visit(dep, path)
			}
		}
		state[s] = 2
	}
	for _, s := range allCoreSubsystems {
		if state[s] == 0 {
			visit(s, nil)
		}
	}
}

func TestCoreSubsystemBoundaries(t *testing.T) {
	const modulePrefix = "github.com/nsgo-dev/nsgo/"

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read core directory: %v", err)
	}
	onDisk := map[string]bool{}
	seenSubs := map[coreSubsystem]int{}
	fset := gotoken.NewFileSet()

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		name := e.Name()
		onDisk[name] = true
		sub, ok := coreFileSubsystem[name]
		if !ok {
			t.Errorf("core/%s is not assigned to a subsystem in coreFileSubsystem (core/subsystems_test.go)", name)
			continue
		}
		seenSubs[sub]++
		allowed := coreSubsystemAllowedImports[sub]
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse core/%s: %v", name, err)
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in core/%s: %v", name, err)
			}
			rel, inMod := strings.CutPrefix(imp, modulePrefix)
			if !inMod {
				continue
			}
			if !slices.Contains(allowed, rel) {
				t.Errorf("core/%s (subsystem %q) imports %s, which is outside allowed imports %v", name, sub, rel, allowed)
			}
		}
	}

	for name := range coreFileSubsystem {
		if !onDisk[name] {
			t.Errorf("coreFileSubsystem lists core/%s, which does not exist on disk", name)
		}
	}
	for _, s := range allCoreSubsystems {
		if seenSubs[s] == 0 {
			t.Errorf("subsystem %q has no files in coreFileSubsystem", s)
		}
	}

	// Verify every extracted core/internal/* package is registered and respects
	// its owning subsystem's dependency rules.
	internalRoot := filepath.Join("internal")
	internalEntries, err := os.ReadDir(internalRoot)
	if err != nil {
		t.Fatalf("read core/internal: %v", err)
	}
	diskInternal := map[string]bool{}
	for _, e := range internalEntries {
		if !e.IsDir() {
			continue
		}
		pkgRel := "core/internal/" + e.Name()
		diskInternal[pkgRel] = true
		sub, ok := coreInternalSubsystem[pkgRel]
		if !ok {
			t.Errorf("%s is not registered in coreInternalSubsystem", pkgRel)
			continue
		}
		allowed := coreSubsystemAllowedImports[sub]
		pkgDir := filepath.Join(internalRoot, e.Name())
		files, err := os.ReadDir(pkgDir)
		if err != nil {
			t.Fatalf("read %s: %v", pkgDir, err)
		}
		for _, fe := range files {
			if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".go") || strings.HasSuffix(fe.Name(), "_test.go") {
				continue
			}
			full := filepath.Join(pkgDir, fe.Name())
			f, err := parser.ParseFile(fset, full, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", full, err)
			}
			for _, spec := range f.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatalf("unquote import in %s: %v", full, err)
				}
				rel, inMod := strings.CutPrefix(imp, modulePrefix)
				if !inMod {
					continue
				}
				if rel == "core" {
					t.Errorf("%s imports core; core/internal/* must never depend upward on core", full)
					continue
				}
				if targetSub, isCoreInternal := coreInternalSubsystem[rel]; isCoreInternal {
					if targetSub != sub && !slices.Contains(coreSubsystemDeps[sub], targetSub) {
						t.Errorf("%s (subsystem %q) imports %s (subsystem %q), violating coreSubsystemDeps", full, sub, rel, targetSub)
					}
					continue
				}
				if !slices.Contains(allowed, rel) {
					t.Errorf("%s (subsystem %q) imports %s, which is outside allowed imports %v", full, sub, rel, allowed)
				}
			}
		}
	}
	for pkgRel := range coreInternalSubsystem {
		if !diskInternal[pkgRel] {
			t.Errorf("coreInternalSubsystem lists %s, which does not exist on disk", pkgRel)
		}
	}
}
