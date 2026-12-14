package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// licensesOptions is what nsgo licenses writes: the notices text to out (-o,
// or standard output when no -o and no -overlay), and the overlay into
// overlayDir (-overlay).
type licensesOptions struct {
	target     string
	out        string
	overlayDir string
}

// collectProjectLicenses collects dir's third-party notices as a release build
// for target links them: the target's build environment and tags, p's license
// policy, and GOFLAGS as they stand. It sets p.thirdPartyNotices.
func collectProjectLicenses(ctx context.Context, p *project, target string) error {
	p.Release = true
	p.buildReleaseTags = p.buildReleaseTags || p.channel() == channelStore || p.channel() == channelSteam
	p.packageLicenses = true
	env, err := vetEnv(ctx, target)
	if err != nil {
		return err
	}
	tags, err := goTags(ctx, p, env, targetTags(target)...)
	if err != nil {
		return err
	}
	if _, err := p.collectLicenseNotices(ctx, target, env, tags, nil, ""); err != nil {
		return err
	}
	return nil
}

// resolveLicensesTarget returns the target nsgo licenses collects notices for:
// the -target value expanded as build expands it, or when -target is empty the
// desktop target GOOS and GOARCH name, as a plain go build in this environment
// would build, defaulting each to the host's.
func resolveLicensesTarget(given string) (string, error) {
	if given == "" {
		goos, goarch := cmp.Or(os.Getenv("GOOS"), runtime.GOOS), cmp.Or(os.Getenv("GOARCH"), runtime.GOARCH)
		if target := desktopTargetName(goos, goarch); target != "" {
			return target, nil
		}
		return "", fmt.Errorf("licenses: GOOS=%s GOARCH=%s names no desktop target; give -target", goos, goarch)
	}
	expanded, err := expandTargets([]string{given})
	if err != nil {
		return "", err
	}
	if len(expanded) != 1 {
		return "", fmt.Errorf("licenses: -target %q names %d targets; name one", given, len(expanded))
	}
	return expanded[0], nil
}

// writeLicensesOverlay writes the notices overlay into dir, which it creates:
// noticesSourceName and overlay.json mapping it into the app package, so
// go build -overlay dir/overlay.json links the notices. dir must be outside
// the app package, as licenseOverlay stages its files outside it for
// -trimpath.
func writeLicensesOverlay(p *project, dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	appDir, err := filepath.EvalSymlinks(p.Dir)
	if err != nil {
		return err
	}
	resolved := abs
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		resolved = real
	}
	rel, err := filepath.Rel(appDir, resolved)
	if err != nil {
		return err
	}
	if rel == "." || filepath.IsLocal(rel) {
		return fmt.Errorf("licenses: -overlay %q is inside the app package; name a directory outside %s", dir, appDir)
	}
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		return err
	}
	_, err = p.writeLicenseOverlayFiles(nil, resolved)
	return err
}

// licensesCommand collects dir's third-party notices and writes them as
// o asks: the text to o.out (standard output for "" and "-"), and the overlay
// into o.overlayDir.
func licensesCommand(ctx context.Context, dir string, o licensesOptions, stdout io.Writer) error {
	target, err := resolveLicensesTarget(o.target)
	if err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if err := collectProjectLicenses(ctx, p, target); err != nil {
		return err
	}
	if o.overlayDir != "" {
		if err := writeLicensesOverlay(p, o.overlayDir); err != nil {
			return err
		}
	}
	switch {
	case o.out == "-" || (o.out == "" && o.overlayDir == ""):
		_, err := io.WriteString(stdout, p.thirdPartyNotices)
		return err
	case o.out != "":
		abs, err := filepath.Abs(o.out)
		if err != nil {
			return err
		}
		return os.WriteFile(abs, []byte(p.thirdPartyNotices), 0o644)
	}
	return nil
}
