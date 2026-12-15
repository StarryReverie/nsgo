package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// command returns the last item of kind in b.
func command(b *driver.MountBatch, kind driver.ItemKind) *driver.MountItem {
	var found *driver.MountItem
	if b == nil {
		return nil
	}
	for i := range b.Items {
		if b.Items[i].Kind == kind {
			found = &b.Items[i]
		}
	}
	return found
}

func TestClipboardReads(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	h.tree.SetEnvironment(Environment{ClipboardItems: true})
	var text string
	var has, hasImage bool
	var img ClipboardImage
	var ok bool
	var files []string
	var formats []string
	cx.ReadClipboard(func(s string) { text = s })
	cx.HasClipboardText(func(b bool) { has = b })
	cx.ReadClipboardImage(func(i ClipboardImage, o bool, _ error) { img, ok = i, o })
	cx.HasClipboardImage(func(b bool) { hasImage = b })
	cx.ReadClipboardFiles(func(u []string) { files = u })
	cx.ClipboardFormats(func(v []string) { formats = v })
	cx.SetClipboardImage([]byte{1, 2, 3})
	b := h.commit()
	var reads []driver.MountItem
	for _, it := range b.Items {
		if it.Kind == driver.ItemReadClipboard {
			reads = append(reads, it)
		}
	}
	want := []driver.ClipboardRead{driver.ClipboardReadText, driver.ClipboardReadHasText, driver.ClipboardReadImage,
		driver.ClipboardReadHasImage, driver.ClipboardReadFiles, driver.ClipboardReadFormats}
	if len(reads) != len(want) {
		t.Fatalf("reads = %+v", reads)
	}
	for i, r := range reads {
		if r.Clipboard != want[i] {
			t.Fatalf("read %d = %v, want %v", i, r.Clipboard, want[i])
		}
	}
	if it := command(b, driver.ItemSetClipboardImage); it == nil || !slices.Equal(it.Data().([]byte), []byte{1, 2, 3}) {
		t.Fatalf("set image = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventClipboard, Count: reads[len(reads)-1].Count,
		Data: driver.ClipboardResult{Formats: []string{"public.utf8-plain-text", "public.png"}}})
	if !slices.Equal(formats, []string{"public.utf8-plain-text", "public.png"}) {
		t.Fatalf("formats = %v", formats)
	}
	answers := []driver.Event{
		{Text: "hi"}, {Finished: true}, {Data: &driver.ClipboardImage{PNG: []byte{9}, Size: Size{Width: 2, Height: 3}}},
		{Finished: true}, {URIs: []string{"file:///a.txt"}},
	}
	for i, ev := range answers {
		ev.Kind, ev.Count = driver.EventClipboard, reads[i].Count
		h.tree.Dispatch(ev)
		h.tree.Dispatch(ev) // answered once
	}
	if text != "hi" || !has || !ok || img.Size.Width != 2 || !hasImage || !slices.Equal(files, []string{"file:///a.txt"}) {
		t.Fatalf("text %q has %v image %+v %v hasImage %v files %v", text, has, img, ok, hasImage, files)
	}
	var err error
	read := func(data *driver.ClipboardImage) {
		cx.ReadClipboardImage(func(_ ClipboardImage, o bool, e error) { ok, err = o, e })
		h.tree.Dispatch(driver.Event{Kind: driver.EventClipboard, Count: command(h.commit(), driver.ItemReadClipboard).Count,
			Data: data})
	}
	read(nil)
	if ok || err != nil {
		t.Fatalf("a clipboard without an image reads as one: %v", err)
	}
	read(&driver.ClipboardImage{TooLarge: MaxClipboardImage + 1})
	if ok || ErrorCode(err) != CodeQuotaExceeded {
		t.Fatalf("too large an image = %v %v", ok, err)
	}
	read(&driver.ClipboardImage{Err: "no decoder"})
	if ok || err == nil || !strings.Contains(err.Error(), "no decoder") {
		t.Fatalf("an unreadable image = %v %v", ok, err)
	}
}

func TestWriteClipboardFiles(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	paths := []string{filepath.Join(t.TempDir(), "a b.txt"), filepath.Join(t.TempDir(), "c.png")}

	var err error
	cx.WriteClipboardFiles(paths, func(e error) { err = e })
	if ErrorCode(err) != CodeUnavailable || command(h.commit(), driver.ItemSetClipboardFiles) != nil {
		t.Fatalf("a platform without clipboard files = %v", err)
	}

	h.tree.SetEnvironment(Environment{ClipboardFiles: true})
	for _, bad := range [][]string{nil, {"relative.txt"}, {paths[0], "x\x00y"}} {
		err = nil
		cx.WriteClipboardFiles(bad, func(e error) { err = e })
		if err == nil || ErrorCode(err) == CodeUnavailable {
			t.Errorf("WriteClipboardFiles(%q) = %v, want an argument error", bad, err)
		}
	}
	if it := command(h.commit(), driver.ItemSetClipboardFiles); it != nil {
		t.Fatalf("rejected paths reached the platform: %+v", it)
	}

	given := []string{paths[0], filepath.Dir(paths[1]) + "/./" + filepath.Base(paths[1])}
	cx.WriteClipboardFiles(given)
	given[0] = "changed"
	it := command(h.commit(), driver.ItemSetClipboardFiles)
	if it == nil || it.Count != 0 || !slices.Equal(it.Data().([]string), paths) {
		t.Fatalf("write = %+v, want the paths cleaned", it)
	}

	called := false
	cx.WriteClipboardFiles(paths, func(e error) { called, err = true, e })
	it = command(h.commit(), driver.ItemSetClipboardFiles)
	if it == nil || it.Count == 0 || called {
		t.Fatalf("a write with done = %+v, called %v", it, called)
	}
	refused := errors.New("refused")
	h.tree.Dispatch(driver.Event{Kind: driver.EventClipboard, Count: it.Count, Data: driver.ClipboardResult{Err: refused}})
	if !called || !errors.Is(err, refused) {
		t.Fatalf("done = %v %v, want the platform's error", called, err)
	}
}

func TestCheckURL(t *testing.T) {
	for _, u := range []string{"https://example.com/a?b=c#d", "HTTPS://example.com", "http://localhost:8080", "mailto:ada@example.com?subject=Hi%20there",
		"tel:+1-555-0100", "sms:+15550100", "maps://?q=Paris", "ms-settings:notifications", "lb://router/stock/700.HK"} {
		if err := CheckURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	long := "https://example.com/" + string(make([]byte, MaxURLLength))
	for _, u := range []string{"", "example.com", "/relative/path", "javascript:alert(1)", "JavaScript:alert(1)",
		"data:text/html,<b>x</b>", "file:///etc/passwd", "blob:https://example.com/1", "about:blank", "asset:/logo.png",
		"search-ms:query=x&crumb=location:\\\\host\\share", "SEARCH-MS:query=x", "search:query=x", "ms-msdt:/id", "ms-officecmd:x",
		"https://exa mple.com", "https://example.com/\n", "https:///path", long} {
		if CheckURL(u) == nil {
			t.Errorf("%.40q is opened", u)
		}
	}
}

func TestCheckLinkURL(t *testing.T) {
	defer func(prev string) { appURLSchemes = prev }(appURLSchemes)
	appURLSchemes = "myapp,my-app"

	for _, u := range []string{
		"https://nsgo.dev",
		"HTTPS://nsgo.dev",
		"Http://example.com",
		"mailto:ada@example.com",
		"MAILTO:ada@example.com",
		"tel:+15550100",
		"myapp://settings",
		"MY-APP://doc/1",
	} {
		if err := CheckLinkURL(u); err != nil {
			t.Errorf("CheckLinkURL(%q) = %v, want nil", u, err)
		}
	}

	for _, u := range []string{
		"",
		"/relative",
		"#anchor",
		"https:///nohost",
		"search-ms:query=x",
		"ms-msdt:/id",
		"ms-officecmd:x",
		"smb://attacker.example/share",
		"slack://open",
		"javascript:alert(1)",
		"file:///etc/passwd",
	} {
		if CheckLinkURL(u) == nil {
			t.Errorf("CheckLinkURL(%q) = nil, want error", u)
		}
	}

	if err := CheckLinkURL("slack://open", "slack"); err != nil {
		t.Errorf("CheckLinkURL with extra scheme failed: %v", err)
	}
	if err := CheckLinkURL("myapp://settings", "slack"); err != nil {
		t.Errorf("CheckLinkURL lost app url_schemes when extra schemes passed: %v", err)
	}
	if CheckLinkURL("javascript:alert(1)", "javascript") == nil {
		t.Error("CheckLinkURL allowed refused scheme via extra")
	}
}

func TestOpenURL(t *testing.T) {
	var cx *Scope
	var hosted []string
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var got []bool
	cx.OpenURL("https://example.com", func(ok bool) { got = append(got, ok) })
	it := command(h.commit(), driver.ItemOpenURL)
	if it == nil || it.Value != "https://example.com" {
		t.Fatalf("item = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventOpenURL, Count: it.Count, Finished: true})
	cx.OpenURL("javascript:alert(1)", func(ok bool) { got = append(got, ok) })
	if command(h.commit(), driver.ItemOpenURL) != nil {
		t.Fatal("a refused URL was sent")
	}
	cx.OpenURL("tel:1", nil)
	h.tree.Dispatch(driver.Event{Kind: driver.EventOpenURL, Count: command(h.commit(), driver.ItemOpenURL).Count})
	if !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("answers = %v", got)
	}

	// An embedding host's handler takes URLs first.
	host := NewHost()
	host.HandleOpenURL(func(u string, answer func(bool)) {
		hosted = append(hosted, u)
		go answer(u == "lb://a")
	})
	var posts []func()
	var mu sync.Mutex
	root := testRoot(RootOptions{Host: host, Post: func(fn func()) { mu.Lock(); posts = append(posts, fn); mu.Unlock() }})
	tree := NewTree(root, ApproxTextEngine{})
	tree.Mount(func(c *Scope) Node { cx = c; return View{} })
	tree.Commit()
	got = nil
	cx.OpenURL("lb://a", func(ok bool) { got = append(got, ok) })
	cx.OpenURL("https://b.example", func(ok bool) { got = append(got, ok) })
	for deadline := time.Now().Add(time.Second); ; {
		mu.Lock()
		n := len(posts)
		mu.Unlock()
		if n == 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	for _, fn := range posts {
		fn()
	}
	b := tree.Commit()
	if !slices.Equal(hosted, []string{"lb://a", "https://b.example"}) || !slices.Equal(got, []bool{true}) ||
		command(b, driver.ItemOpenURL).Value != "https://b.example" {
		t.Fatalf("hosted %v answers %v", hosted, got)
	}
}

// LookUp hands the platform the text and its box in the surface, a box in a view placed by the view's frame, only where the environment has the panel.
func TestLookUp(t *testing.T) {
	var cx *Scope
	var area Ref
	h := newHost(t, Size{Width: 200, Height: 200}, func(c *Scope) Node {
		cx = c
		return View{Style: Style{Padding: Edges{Top: 30, Left: 20}}, Children: []Node{
			View{Ref: &area, Style: Style{Width: Pt(100), Height: Pt(50)}},
		}}
	})
	h.tree.SetEnvironment(Environment{OS: OSMacOS, CanLookUp: true})
	h.commit()
	at := Bounds{Origin: Point{X: 12, Y: 18}, Size: Size{Width: 40, Height: 20}}
	if !cx.LookUp("word", nil, at) {
		t.Fatal("LookUp answered false where the environment has the panel")
	}
	if it := command(h.commit(), driver.ItemLookUp); it == nil || it.Value != "word" || it.Frame != at {
		t.Fatalf("in the surface: %+v", it)
	}
	if !cx.LookUp("word", &area, at) {
		t.Fatal("LookUp in a view answered false")
	}
	want := Bounds{Origin: Point{X: 32, Y: 48}, Size: at.Size}
	if it := command(h.commit(), driver.ItemLookUp); it == nil || it.Frame != want {
		t.Fatalf("in a view: %+v, want its frame %v", it, want)
	}
	var unmounted Ref
	if cx.LookUp("word", &unmounted, at) || cx.LookUp(" \n", nil, at) || command(h.commit(), driver.ItemLookUp) != nil {
		t.Fatal("LookUp went to the platform for a view not mounted or blank text")
	}
	h.tree.SetEnvironment(Environment{OS: OSWindows})
	h.commit()
	if cx.LookUp("word", nil, at) || command(h.commit(), driver.ItemLookUp) != nil {
		t.Fatal("LookUp went to a platform without the panel")
	}
}

func TestQuickLook(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	dir := t.TempDir()
	first := filepath.Join(dir, "first.txt")
	second := filepath.Join(dir, "second.txt")
	if err := os.WriteFile(first, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.tree.SetEnvironment(Environment{OS: OSMacOS, CanLookUp: true})
	h.commit()
	if cx.QuickLook([]string{first}, 0) {
		t.Fatal("QuickLook answered true where the environment has a dictionary panel but no preview panel")
	}
	h.tree.SetEnvironment(Environment{OS: OSMacOS, CanQuickLook: true})
	h.commit()
	if !cx.QuickLook([]string{first, second}, 1) {
		t.Fatal("QuickLook answered false where the environment has a preview panel")
	}
	it := command(h.commit(), driver.ItemQuickLook)
	if it == nil || it.QuickLook() == nil || !slices.Equal(it.QuickLook().Paths, []string{first, second}) || it.QuickLook().Index != 1 {
		t.Fatalf("quick look = %+v", it)
	}
	if cx.QuickLook([]string{filepath.Join(dir, "missing")}, 0) || cx.QuickLook([]string{first, dir}, 0) {
		t.Fatal("a missing path or a folder opened Quick Look")
	}
	if !cx.QuickLook([]string{first, second}, 5) {
		t.Fatal("QuickLook answered false for an index past the end")
	}
	if it := command(h.commit(), driver.ItemQuickLook); it == nil || it.QuickLook().Index != 1 {
		t.Fatalf("an index past the end = %+v, want the last file", it)
	}
	h.tree.SetEnvironment(Environment{OS: OSWindows})
	h.commit()
	if cx.QuickLook([]string{first}, 0) {
		t.Fatal("unsupported target opened Quick Look")
	}
}

func TestRequestReview(t *testing.T) {
	var cx *Scope
	var can []bool
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node {
		cx = c
		cx.Effect(func() { can = append(can, cx.Env().CanRequestReview()) })
		return View{}
	})
	h.commit()
	if cx.Env().CanRequestReview() {
		t.Fatal("default environment reports CanRequestReview true")
	}
	cx.RequestReview()
	if it := command(h.commit(), driver.ItemRequestReview); it != nil {
		t.Fatalf("unsupported environment sent %+v", it)
	}

	for _, os := range []OS{OSMacOS, OSIOS, OSAndroid} {
		h.tree.SetEnvironment(Environment{OS: os, CanRequestReview: true})
		h.commit()
		if !cx.Env().CanRequestReview() {
			t.Fatalf("%s: CanRequestReview = false, want true", os)
		}
		cx.RequestReview()
		it := command(h.commit(), driver.ItemRequestReview)
		if it == nil {
			t.Fatalf("%s: RequestReview did not send ItemRequestReview", os)
		}
		if got := it.Kind.String(); got != "ItemRequestReview" {
			t.Fatalf("ItemRequestReview.String() = %q", got)
		}
		if !strings.Contains(it.TraceLine(), "request-review") {
			t.Fatalf("TraceLine = %q, want request-review", it.TraceLine())
		}
	}

	for _, os := range []OS{OSWindows, OSLinux, OSWeb} {
		h.tree.SetEnvironment(Environment{OS: os})
		h.commit()
		if cx.Env().CanRequestReview() {
			t.Fatalf("%s: CanRequestReview = true, want false", os)
		}
		cx.RequestReview()
		if it := command(h.commit(), driver.ItemRequestReview); it != nil {
			t.Fatalf("%s: unsupported target sent %+v", os, it)
		}
	}

	if !slices.Equal(can, []bool{false, true, false}) {
		t.Fatalf("CanRequestReview signal transitions = %v, want [false true false]", can)
	}

	// Confined scope cannot request a review without user activation.
	h.tree.SetEnvironment(Environment{OS: OSIOS, CanRequestReview: true})
	h.commit()
	confined := cx.Child()
	confined.Run(func() {
		confined.Confine()
		confined.RequestReview()
	})
	if it := command(h.commit(), driver.ItemRequestReview); it != nil {
		t.Fatalf("confined scope sent %+v without user activation", it)
	}
}

func TestPickImages(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var got []PickedFile
	cx.PickImages(PickOptions{Multiple: true, Limit: 2, MaxDimension: 1000, Quality: 3}, func(f []PickedFile) { got = f })
	it := command(h.commit(), driver.ItemPickImages)
	if it == nil || *it.Pick() != (driver.PickRequest{Limit: 2, MaxDimension: 1000, Quality: 1}) {
		t.Fatalf("pick = %+v", it)
	}
	png := []byte("\x89PNG\r\n\x1a\n....")
	h.tree.Dispatch(driver.Event{Kind: driver.EventPick, Count: it.Count, Data: []driver.PickedFile{
		{Name: "IMG_1.HEIC", MIME: "image/jpeg"}, {Name: "/tmp/shot", Data: png}, {Name: "third.png"}}})
	if len(got) != 2 || got[0].Name != "IMG_1.jpg" || got[1].Name != "shot.png" || got[1].MIME != "image/png" {
		t.Fatalf("files = %+v", got)
	}
	cx.PickImages(PickOptions{Limit: 5}, nil)
	if r := command(h.commit(), driver.ItemPickImages).Pick(); r.Limit != 1 {
		t.Fatalf("a single pick asks for %d", r.Limit)
	}
	cx.PickImages(PickOptions{Multiple: true}, nil)
	if r := command(h.commit(), driver.ItemPickImages).Pick(); r.Limit != MaxPicked {
		t.Fatalf("a pick without a limit asks for %d", r.Limit)
	}
}

func TestTakePhoto(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var got *PickedFile
	var gotErr error
	answered := 0
	take := func(p *PickedFile, err error) { got, gotErr = p, err; answered++ }
	cx.TakePhoto(PhotoOptions{}, take)
	if answered != 1 || !errors.Is(gotErr, ErrNoCamera) || command(h.commit(), driver.ItemTakePhoto) != nil {
		t.Fatalf("without a camera: %+v, %v", got, gotErr)
	}
	h.tree.SetEnvironment(Environment{Camera: true})
	h.commit()
	cx.TakePhoto(PhotoOptions{MaxDimension: 2048, Quality: 3}, take)
	it := command(h.commit(), driver.ItemTakePhoto)
	if it == nil || *it.Pick() != (driver.PickRequest{Limit: 1, MaxDimension: 2048, Quality: 1}) {
		t.Fatalf("photo = %+v", it)
	}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	h.tree.Dispatch(driver.Event{Kind: driver.EventPick, Count: it.Count, Data: []driver.PickedFile{{Name: "IMG_7", Data: jpeg}}})
	if answered != 2 || gotErr != nil || got == nil || got.Name != "IMG_7.jpg" || got.MIME != "image/jpeg" {
		t.Fatalf("photo taken = %+v, %v", got, gotErr)
	}
	cx.TakePhoto(PhotoOptions{}, take)
	it = command(h.commit(), driver.ItemTakePhoto)
	h.tree.Dispatch(driver.Event{Kind: driver.EventPick, Count: it.Count})
	if answered != 3 || got != nil || gotErr != nil {
		t.Fatalf("a cancel answers %+v, %v", got, gotErr)
	}
	cx.TakePhoto(PhotoOptions{}, take)
	it = command(h.commit(), driver.ItemTakePhoto)
	h.tree.Dispatch(driver.Event{Kind: driver.EventPick, Count: it.Count, Text: "camera access denied"})
	if answered != 4 || got != nil || gotErr == nil || gotErr.Error() != "camera access denied" {
		t.Fatalf("a failure answers %+v, %v", got, gotErr)
	}
	cx.TakePhoto(PhotoOptions{}, take)
	it = command(h.commit(), driver.ItemTakePhoto)
	h.tree.Dispatch(driver.Event{Kind: driver.EventPick, Count: it.Count, Text: driver.NoCamera})
	if answered != 5 || got != nil || !errors.Is(gotErr, ErrNoCamera) {
		t.Fatalf("a camera gone before it showed answers %+v, %v", got, gotErr)
	}
}

func TestPickFiles(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var got []File
	var gotErr error
	answered := 0
	pick := func(files []File, err error) { got, gotErr = files, err; answered++ }
	cx.PickFiles(PickFilesOptions{Multiple: true, Limit: 2, Title: "Choose videos", Button: "Open", TypesName: "Videos", Start: "/videos", Types: []string{" Application/PDF", "zip", "", "image/*"}}, pick)
	it := command(h.commit(), driver.ItemPickFiles)
	if it == nil || it.Files().Limit != 2 || it.Files().Title != "Choose videos" || it.Files().Button != "Open" || it.Files().TypesName != "Videos" || it.Files().Start != "/videos" || !slices.Equal(it.Files().Types, []string{"application/pdf", ".zip", "image/*"}) {
		t.Fatalf("pick = %+v", it)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.File{
		{Path: path}, {Name: "notes", Path: filepath.Join(dir, "gone")}, {Name: "third.zip"}}})
	if answered != 1 || gotErr != nil || len(got) != 2 {
		t.Fatalf("files = %+v, %v", got, gotErr)
	}
	if f := got[0]; f.Name != "report.pdf" || f.MIME != "application/pdf" || f.Size != 8 || f.Modified.IsZero() {
		t.Fatalf("file = %+v", f)
	}
	if f := got[1]; f.MIME != "application/octet-stream" || f.Size != 0 {
		t.Fatalf("a file without a type or a size = %+v", f)
	}
	cx.PickFiles(PickFilesOptions{Types: []string{"text/plain", "*/*"}}, pick)
	it = command(h.commit(), driver.ItemPickFiles)
	if it.Files().Limit != 1 || it.Files().Types != nil || it.Files().Title != "" || it.Files().Button != "" || it.Files().TypesName != "" || it.Files().Start != "" {
		t.Fatalf("a single pick of every file without hints = %+v", it.Files())
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: "provider failed"})
	if gotErr == nil || gotErr.Error() != "provider failed" || got != nil {
		t.Fatalf("a failed pick answers %+v, %v", got, gotErr)
	}
}

func TestPickDirectories(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var got []Directory
	var gotErr error
	answered := 0
	pick := func(dirs []Directory, err error) { got, gotErr = dirs, err; answered++ }
	cx.PickDirectories(PickDirectoriesOptions{Multiple: true, Limit: 2, Title: "Import library", Button: "Import", Start: "/library"}, pick)
	it := command(h.commit(), driver.ItemPickDirectories)
	if it == nil || it.Directories().Limit != 2 || it.Directories().Title != "Import library" || it.Directories().Button != "Import" || it.Directories().Start != "/library" {
		t.Fatalf("pick = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.Directory{
		{Path: filepath.Join("home", "photos")}, {Name: "Music", Path: "/m"}, {Path: "/third"}}})
	if answered != 1 || gotErr != nil || len(got) != 2 || got[0].Name != "photos" || got[1].Name != "Music" {
		t.Fatalf("dirs = %+v, %v", got, gotErr)
	}
	cx.PickDirectories(PickDirectoriesOptions{Limit: 5}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	if it.Directories().Limit != 1 || it.Directories().Title != "" || it.Directories().Button != "" || it.Directories().Start != "" {
		t.Fatalf("a single pick without hints = %+v", it.Directories())
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
	if answered != 2 || gotErr != nil || got != nil {
		t.Fatalf("a cancelled pick answers %+v, %v", got, gotErr)
	}
	cx.PickDirectories(PickDirectoriesOptions{}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoDirectoryPicker})
	if gotErr == nil || gotErr.Error() != driver.NoDirectoryPicker || got != nil {
		t.Fatalf("a failed pick answers %+v, %v", got, gotErr)
	}

	// Persist option forwards to DirectoriesRequest and preserves returned tokens.
	cx.PickDirectories(PickDirectoriesOptions{Persist: true}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	if it == nil || !it.Directories().Persist {
		t.Fatalf("persist pick = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.Directory{
		{Name: "Music", Token: "content://provider/tree/primary%3AMusic"}}})
	if gotErr != nil || len(got) != 1 || got[0].Token != "content://provider/tree/primary%3AMusic" || got[0].Writable {
		t.Fatalf("persisted dirs = %+v, %v", got, gotErr)
	}

	// Write forwards to DirectoriesRequest; a folder on disk, or one whose grant writes, comes back Writable with a token that reopens it for writing.
	cx.PickDirectories(PickDirectoriesOptions{Persist: true, Write: true}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	if it == nil || !it.Directories().Write || !it.Directories().Persist {
		t.Fatalf("write pick = %+v", it)
	}
	dir := t.TempDir()
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.Directory{{Path: dir, Token: dir}}})
	if gotErr != nil || len(got) != 1 || !got[0].Writable || got[0].Token != "rw:"+dir {
		t.Fatalf("writable dirs = %+v, %v", got, gotErr)
	}
	w, err := got[0].Create("a.part")
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := got[0].Rename("a.part", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	cx.PickDirectories(PickDirectoriesOptions{Write: true}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.Directory{{Name: "Music", FS: fstest.MapFS{}, Token: "content://t"}}})
	if len(got) != 1 || got[0].Writable || got[0].Token != "content://t" {
		t.Fatalf("a folder the platform cannot write = %+v", got)
	}
	if _, err := got[0].Create("a"); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Create in a folder the platform cannot write = %v, want ErrUnsupported", err)
	}
	// Without Write, a folder on disk refuses writes too, as on every platform.
	cx.PickDirectories(PickDirectoriesOptions{}, pick)
	it = command(h.commit(), driver.ItemPickDirectories)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: []driver.Directory{{Path: dir}}})
	if len(got) != 1 || got[0].Writable {
		t.Fatalf("a folder picked without Write = %+v", got)
	}
	if err := got[0].Remove("a"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Remove in a folder picked without Write = %v, want ErrPermission", err)
	}
}

func TestOpenAndReleaseDirectory(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()

	// Empty token fails synchronously for OpenDirectory and succeeds for ReleaseDirectory.
	var openDir Directory
	var openErr error
	cx.OpenDirectory("", func(d Directory, err error) { openDir, openErr = d, err })
	if openErr == nil {
		t.Fatal("OpenDirectory(\"\") succeeded, want error")
	}
	if command(h.commit(), driver.ItemOpenDirectory) != nil {
		t.Fatal("OpenDirectory(\"\") emitted a mount item")
	}

	relCalled := false
	var relErr error
	cx.ReleaseDirectory("", func(err error) { relCalled, relErr = true, err })
	if !relCalled || relErr != nil {
		t.Fatalf("ReleaseDirectory(\"\") = called=%v err=%v", relCalled, relErr)
	}
	if command(h.commit(), driver.ItemReleaseDirectory) != nil {
		t.Fatal("ReleaseDirectory(\"\") emitted a mount item")
	}

	// Successful reopen fills Name from Path when empty and preserves refreshed Token.
	cx.OpenDirectory("tok-1", func(d Directory, err error) { openDir, openErr = d, err })
	it := command(h.commit(), driver.ItemOpenDirectory)
	if it == nil || it.Value != "tok-1" {
		t.Fatalf("open item = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: driver.Directory{Path: "/music/classical", Token: "tok-1-fresh"}})
	if openErr != nil || openDir.Name != "classical" || openDir.Path != "/music/classical" || openDir.Token != "tok-1-fresh" {
		t.Fatalf("reopened = %+v, %v", openDir, openErr)
	}

	// A token marked for writing reaches the platform as the platform made it, with On; the reopened folder is Writable and keeps its mark.
	cx.OpenDirectory("rw:tok-w", func(d Directory, err error) { openDir, openErr = d, err })
	it = command(h.commit(), driver.ItemOpenDirectory)
	if it == nil || it.Value != "tok-w" || !it.On {
		t.Fatalf("writable open item = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: driver.Directory{Path: "/music/classical", Token: "tok-w"}})
	if openErr != nil || !openDir.Writable || openDir.Token != "rw:tok-w" {
		t.Fatalf("reopened for writing = %+v, %v", openDir, openErr)
	}
	// A grant that no longer writes reopens for reading, with a token that says so.
	cx.OpenDirectory("rw:content://t", func(d Directory, err error) { openDir, openErr = d, err })
	it = command(h.commit(), driver.ItemOpenDirectory)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: driver.Directory{FS: fstest.MapFS{}, Token: "content://t"}})
	if openErr != nil || openDir.Writable || openDir.Token != "content://t" {
		t.Fatalf("reopened without a write grant = %+v, %v", openDir, openErr)
	}
	cx.ReleaseDirectory("rw:tok-w", func(err error) { relErr = err })
	it = command(h.commit(), driver.ItemReleaseDirectory)
	if it == nil || it.Value != "tok-w" || !it.On {
		t.Fatalf("writable release item = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})

	// Unsupported platform maps driver.NoDirectoryPersistence to CodeUnavailable.
	cx.OpenDirectory("tok-2", func(d Directory, err error) { openDir, openErr = d, err })
	it = command(h.commit(), driver.ItemOpenDirectory)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoDirectoryPersistence})
	if ErrorCode(openErr) != CodeUnavailable {
		t.Fatalf("unsupported OpenDirectory error = %v (code %q), want CodeUnavailable", openErr, ErrorCode(openErr))
	}

	// Revoked/failed reopen surfaces the error.
	cx.OpenDirectory("tok-revoked", func(d Directory, err error) { openDir, openErr = d, err })
	it = command(h.commit(), driver.ItemOpenDirectory)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: "directory grant is no longer held"})
	if openErr == nil || openErr.Error() != "directory grant is no longer held" {
		t.Fatalf("revoked OpenDirectory error = %v", openErr)
	}

	// ReleaseDirectory success and unsupported platform.
	cx.ReleaseDirectory("tok-1", func(err error) { relErr = err })
	it = command(h.commit(), driver.ItemReleaseDirectory)
	if it == nil || it.Value != "tok-1" {
		t.Fatalf("release item = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
	if relErr != nil {
		t.Fatalf("ReleaseDirectory error = %v", relErr)
	}

	cx.ReleaseDirectory("tok-1", func(err error) { relErr = err })
	it = command(h.commit(), driver.ItemReleaseDirectory)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoDirectoryPersistence})
	if ErrorCode(relErr) != CodeUnavailable {
		t.Fatalf("unsupported ReleaseDirectory error = %v (code %q), want CodeUnavailable", relErr, ErrorCode(relErr))
	}
}

func TestSaveFile(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	dir := t.TempDir()
	src := filepath.Join(dir, "download.bin")
	if err := os.WriteFile(src, []byte("bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved, answered, savedAt := false, 0, ""
	var saveErr error
	save := func(ok bool, path string, err error) { saved, savedAt, saveErr = ok, path, err; answered++ }
	start := t.TempDir()
	cx.SaveFile(SaveOptions{Path: src, Start: start}, save)
	it := command(h.commit(), driver.ItemSaveFile)
	if it == nil || it.Save().Name != "download.bin" || it.Save().MIME != "application/octet-stream" || it.Save().Path != src || it.Save().Start != start {
		t.Fatalf("save = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true, Data: "/chosen/download.bin"})
	if answered != 1 || !saved || savedAt != "/chosen/download.bin" || saveErr != nil {
		t.Fatalf("saved = %v at %q, %v", saved, savedAt, saveErr)
	}
	cx.SaveFile(SaveOptions{Name: "../notes/a.txt", Data: []byte("hi"), Start: "relative", Types: []string{" .crychic_theme.yaml ", "yaml"}, TypesName: "Theme"}, save)
	it = command(h.commit(), driver.ItemSaveFile)
	if it.Save().Name != "a.txt" || it.Save().MIME != "text/plain" || it.Save().Start != "" || it.Save().TypesName != "Theme" || !slices.Equal(it.Save().Types, []string{".crychic_theme.yaml", ".yaml"}) {
		t.Fatalf("save = %+v", it.Save())
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
	if answered != 2 || saved || saveErr != nil {
		t.Fatalf("a cancelled save answers %v, %v", saved, saveErr)
	}
	cx.SaveFile(SaveOptions{Path: filepath.Join(dir, "missing")}, save)
	if answered != 3 || saveErr == nil || command(h.commit(), driver.ItemSaveFile) != nil {
		t.Fatalf("a save of a missing file asked the platform, or answered %v", saveErr)
	}
}

func TestChooseSaveDestination(t *testing.T) {
	for _, host := range []OS{OSMacOS, OSWindows, OSLinux} {
		t.Run(string(host), func(t *testing.T) {
			var cx *Scope
			h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
			h.commit()
			h.tree.SetEnvironment(Environment{OS: host})
			start := t.TempDir()
			var gotPath string
			var gotErr error
			answered := 0
			done := func(path string, err error) { gotPath, gotErr = path, err; answered++ }

			// Path (even missing) and Data are ignored; Name and Start are normalized.
			cx.ChooseSaveDestination(SaveOptions{
				Name:  "../exports/report.csv",
				Path:  filepath.Join(start, "missing"),
				Data:  []byte("ignored"),
				Start: start,
			}, done)
			it := command(h.commit(), driver.ItemSaveFile)
			if it == nil {
				t.Fatal("missing ItemSaveFile")
			}
			req := it.Save()
			if !req.ChooseOnly || req.Photo || req.Path != "" || req.Data != nil || req.Name != "report.csv" || req.MIME != "text/csv" || req.Start != start {
				t.Fatalf("save request = %+v", req)
			}
			h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true, Data: "/chosen/report.csv"})
			if answered != 1 || gotPath != "/chosen/report.csv" || gotErr != nil {
				t.Fatalf("chosen = %q, %v (answered=%d)", gotPath, gotErr, answered)
			}

			// Cancel returns "", nil.
			cx.ChooseSaveDestination(SaveOptions{Name: "report.csv"}, done)
			it = command(h.commit(), driver.ItemSaveFile)
			h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
			if answered != 2 || gotPath != "" || gotErr != nil {
				t.Fatalf("cancel = %q, %v (answered=%d)", gotPath, gotErr, answered)
			}

			// Platform refusal via Accept clears path when not chosen.
			refused := errors.New("reserved destination")
			cx.ChooseSaveDestination(SaveOptions{
				Name: "report.csv",
				Accept: func(path string) error {
					if path == "/protected.csv" {
						return refused
					}
					return nil
				},
			}, done)
			it = command(h.commit(), driver.ItemSaveFile)
			if !it.Save().Preflight || !it.Save().ChooseOnly {
				t.Fatalf("preflight request = %+v", it.Save())
			}
			h.tree.Dispatch(driver.Event{Kind: driver.EventSavePreflight, Count: it.Count, Text: "/protected.csv", Data: uint32(1)})
			ans := command(h.commit(), driver.ItemSavePreflightAnswer)
			if ans == nil || ans.On {
				t.Fatalf("preflight answer = %+v, want refused", ans)
			}
			h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Data: "/protected.csv", Text: refused.Error()})
			if answered != 3 || gotPath != "" || gotErr != refused {
				t.Fatalf("refused = %q, %v (want \"\", %v)", gotPath, gotErr, refused)
			}
		})
	}

	for _, tc := range []struct {
		name string
		env  Environment
	}{
		{"ios", Environment{OS: OSIOS}},
		{"android", Environment{OS: OSAndroid}},
		{"web", Environment{OS: OSWeb}},
		{"simulated macos", Environment{OS: OSMacOS, Simulated: true}},
		{"simulated linux", Environment{OS: OSLinux, Simulated: true}},
	} {
		t.Run("unavailable/"+tc.name, func(t *testing.T) {
			var cx *Scope
			h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
			h.commit()
			h.tree.SetEnvironment(tc.env)
			called := false
			cx.ChooseSaveDestination(SaveOptions{Name: "report.txt"}, func(path string, err error) {
				called = true
				if path != "" || !errors.Is(err, errors.ErrUnsupported) {
					t.Errorf("got %q, %v; want \"\", Unavailable", path, err)
				}
			})
			if !called {
				t.Fatal("callback was not called")
			}
			if it := command(h.commit(), driver.ItemSaveFile); it != nil {
				t.Fatalf("unexpected ItemSaveFile: %+v", it)
			}
		})
	}

	t.Run("detached scope", func(t *testing.T) {
		cx := NewRoot(RootOptions{})
		called := false
		cx.ChooseSaveDestination(SaveOptions{Name: "report.txt"}, func(string, error) { called = true })
		if called {
			t.Fatal("detached scope called done")
		}
	})
}

func TestSaveFileRepeatedPreflight(t *testing.T) {
	refused := errors.New("the app owns this name")
	for _, cancel := range []bool{false, true} {
		var cx *Scope
		h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
		h.commit()
		var got []string
		answers := 0
		var saved bool
		var path string
		var saveErr error
		cx.SaveFile(SaveOptions{Accept: func(chosen string) error {
			got = append(got, chosen)
			if chosen == "/protected.txt" {
				return refused
			}
			return nil
		}}, func(ok bool, chosen string, err error) {
			answers++
			saved, path, saveErr = ok, chosen, err
		})
		id := command(h.commit(), driver.ItemSaveFile).Count
		check := func(path string, attempt uint32, approved bool) {
			t.Helper()
			ev := driver.Event{Kind: driver.EventSavePreflight, Count: id, Text: path, Data: attempt}
			h.tree.Dispatch(ev)
			h.tree.Dispatch(ev) // a duplicate must not rerun Accept
			it := command(h.commit(), driver.ItemSavePreflightAnswer)
			if it == nil || it.Count != id || it.Data() != attempt || it.On != approved {
				t.Fatalf("preflight answer = %+v", it)
			}
		}
		check("/protected.txt", 1, false)
		if cancel {
			h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: id, Data: "/protected.txt", Text: refused.Error()})
			if answers != 1 || saved || path != "/protected.txt" || saveErr != refused || !slices.Equal(got, []string{"/protected.txt"}) {
				t.Fatalf("cancel = %v at %q with %v, %d answers and checks %v", saved, path, saveErr, answers, got)
			}
			continue
		}
		check("/new.txt", 2, true)
		h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: id, Data: "/new.txt", Finished: true})
		if answers != 1 || !saved || path != "/new.txt" || saveErr != nil || !slices.Equal(got, []string{"/protected.txt", "/new.txt"}) {
			t.Fatalf("retry = %v at %q with %v, %d answers and checks %v", saved, path, saveErr, answers, got)
		}
	}
}

func TestOpenFile(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	dir := t.TempDir()
	src := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(src, []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, answered := false, 0
	var openErr error
	open := func(ok bool, err error) { opened, openErr = ok, err; answered++ }
	cx.OpenFile(SharedFile{Path: src}, open)
	it := command(h.commit(), driver.ItemOpenFile)
	if it == nil || !reflect.DeepEqual(*it.Open(), driver.SharedFile{Path: src, Name: "report.pdf", MIME: "application/pdf"}) {
		t.Fatalf("open = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true})
	if answered != 1 || !opened || openErr != nil {
		t.Fatalf("opened = %v, %v", opened, openErr)
	}
	cx.OpenFile(SharedFile{Path: src, Name: "../Q3.bin", MIME: "application/x-q"}, open)
	it = command(h.commit(), driver.ItemOpenFile)
	if it.Open().Name != "Q3.bin" || it.Open().MIME != "application/x-q" {
		t.Fatalf("open = %+v", it.Open())
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
	if answered != 2 || opened || openErr != nil {
		t.Fatalf("a file no app opens answers %v, %v", opened, openErr)
	}
	cx.OpenFile(SharedFile{Path: src}, open)
	it = command(h.commit(), driver.ItemOpenFile)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoFileOpener})
	if answered != 3 || openErr == nil || openErr.Error() != driver.NoFileOpener {
		t.Fatalf("a failed open answers %v", openErr)
	}
	for _, path := range []string{"", filepath.Join(dir, "missing"), dir} {
		cx.OpenFile(SharedFile{Path: path}, open)
		if openErr == nil || command(h.commit(), driver.ItemOpenFile) != nil {
			t.Fatalf("opening %q asked the platform, or answered %v", path, openErr)
		}
	}
	// A desktop opens a folder in its file manager.
	h.tree.SetEnvironment(Environment{OS: OSMacOS})
	cx.OpenFile(SharedFile{Path: dir}, open)
	it = command(h.commit(), driver.ItemOpenFile)
	if it == nil || !reflect.DeepEqual(*it.Open(), driver.SharedFile{Path: dir, Name: filepath.Base(dir), MIME: "inode/directory"}) {
		t.Fatalf("a folder opens as %+v", it)
	}
}

func TestRevealAndTrashFile(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var revealErr error
	cx.RevealFile(path, func(err error) { revealErr = err })
	it := command(h.commit(), driver.ItemRevealFile)
	if it == nil || it.Open().Path != path {
		t.Fatalf("reveal = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true})
	if revealErr != nil {
		t.Fatal(revealErr)
	}
	var trashed string
	var trashErr error
	cx.TrashFile(path, func(at string, err error) { trashed, trashErr = at, err })
	it = command(h.commit(), driver.ItemTrashFile)
	if it == nil || it.Open().Path != path {
		t.Fatalf("trash = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true, Data: "/Trash/report.txt"})
	if trashed != "/Trash/report.txt" || trashErr != nil {
		t.Fatalf("trashed = %q, %v", trashed, trashErr)
	}
	cx.TrashFile(filepath.Join(dir, "missing"), nil)
	if command(h.commit(), driver.ItemTrashFile) != nil {
		t.Fatal("missing path asked platform")
	}
	cx.TrashFile(path, func(_ string, err error) { trashErr = err })
	it = command(h.commit(), driver.ItemTrashFile)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoTrash})
	if !errors.Is(trashErr, ErrNoTrash) {
		t.Fatalf("no trash = %v", trashErr)
	}
}

func TestShare(t *testing.T) {
	var cx *Scope
	var anchor Ref
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node {
		cx = c
		return View{Children: []Node{View{Ref: &anchor, Style: Style{Width: Pt(40), Height: Pt(20)}}}}
	})
	h.commit()
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.png")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	shown, answered := false, 0
	var shareErr error
	share := func(ok bool, err error) { shown, shareErr = ok, err; answered++ }
	cx.Share(ShareOptions{Files: []SharedFile{{Path: a, Name: "Notes.txt"}, {Path: b}}, Text: "hi", Anchor: &anchor}, share)
	it := command(h.commit(), driver.ItemShare)
	want := []driver.SharedFile{{Path: a, Name: "Notes.txt", MIME: "text/plain"}, {Path: b, Name: "b.png", MIME: "image/png"}}
	if it == nil || !reflect.DeepEqual(it.Share().Files, want) || it.Share().Text != "hi" || it.Share().From.Size != (Size{Width: 40, Height: 20}) {
		t.Fatalf("share = %+v", it.Share())
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true})
	if answered != 1 || !shown || shareErr != nil {
		t.Fatalf("shown = %v, %v", shown, shareErr)
	}
	cx.Share(ShareOptions{Files: []SharedFile{{Data: []byte("hello"), Name: "../note.txt"}, {Data: []byte{}}}}, share)
	it = command(h.commit(), driver.ItemShare)
	wantBytes := []driver.SharedFile{
		{Data: []byte("hello"), Name: "note.txt", MIME: "text/plain"},
		{Data: []byte{}, Name: "file", MIME: "application/octet-stream"},
	}
	if it == nil || !reflect.DeepEqual(it.Share().Files, wantBytes) {
		t.Fatalf("byte share = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count})
	if answered != 2 || shown || shareErr != nil {
		t.Fatalf("cancelled share = %v, %v", shown, shareErr)
	}
	cx.Share(ShareOptions{Text: "https://example.com"}, share)
	it = command(h.commit(), driver.ItemShare)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Text: driver.NoShareSheet})
	if answered != 3 || shown || shareErr == nil {
		t.Fatalf("a failed share answers %v, %v", shown, shareErr)
	}
	for _, o := range []ShareOptions{{}, {Files: []SharedFile{{}}}, {Files: []SharedFile{{Path: a}, {Path: filepath.Join(dir, "missing")}}}} {
		cx.Share(o, share)
		if shareErr == nil || command(h.commit(), driver.ItemShare) != nil {
			t.Fatalf("share %+v asked the platform, or answered %v", o, shareErr)
		}
	}
}

func TestInstallPackage(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	apk := filepath.Join(t.TempDir(), "update.apk")
	if err := os.WriteFile(apk, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	started, allowed, opened := false, true, true
	var installErr error
	cx.InstallPackage(apk, func(ok bool, err error) { started, installErr = ok, err })
	cx.CanInstallPackages(func(ok bool) { allowed = ok })
	cx.OpenInstallSettings(func(ok bool) { opened = ok })
	if installErr == nil || allowed || opened || len(h.commit().Items) != 0 {
		t.Fatalf("off Android: %v, %v, %v", installErr, allowed, opened)
	}

	// A web build that runs as Android has no installer.
	h.tree.SetEnvironment(Environment{OS: OSAndroid, Simulated: true})
	h.commit()
	installErr, allowed, opened = nil, true, true
	cx.InstallPackage(apk, func(ok bool, err error) { started, installErr = ok, err })
	cx.CanInstallPackages(func(ok bool) { allowed = ok })
	cx.OpenInstallSettings(func(ok bool) { opened = ok })
	if installErr == nil || allowed || opened || len(h.commit().Items) != 0 {
		t.Fatalf("simulated Android: %v, %v, %v", installErr, allowed, opened)
	}

	h.tree.SetEnvironment(Environment{OS: OSAndroid})
	h.commit()
	cx.InstallPackage(apk, func(ok bool, err error) { started, installErr = ok, err })
	it := command(h.commit(), driver.ItemInstallPackage)
	if it == nil || it.Open().Path != apk || it.Open().MIME != "application/vnd.android.package-archive" {
		t.Fatalf("install = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true})
	if !started || installErr != nil {
		t.Fatalf("started = %v, %v", started, installErr)
	}
	cx.CanInstallPackages(func(ok bool) { allowed = ok })
	it = command(h.commit(), driver.ItemCanInstallPackages)
	h.tree.Dispatch(driver.Event{Kind: driver.EventFiles, Count: it.Count, Finished: true})
	if !allowed {
		t.Fatal("not allowed")
	}
	cx.InstallPackage(filepath.Join(filepath.Dir(apk), "missing.apk"), func(ok bool, err error) { started, installErr = ok, err })
	if installErr == nil || command(h.commit(), driver.ItemInstallPackage) != nil {
		t.Fatalf("installing a missing file answered %v", installErr)
	}
}

func TestSharedFileStage(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "x1.bin")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := (driver.SharedFile{Path: src, Name: "x1.bin"}).Stage(filepath.Join(dir, "share")); err != nil || p != src {
		t.Fatalf("a file under its own name staged as %q, %v", p, err)
	}
	stage := filepath.Join(dir, "share")
	old := filepath.Join(stage, "old")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-2 * driver.ShareStageAge)
	os.Chtimes(old, then, then)
	p, err := (driver.SharedFile{Path: src, Name: "Report.bin"}).Stage(stage)
	if err != nil || filepath.Base(p) != "Report.bin" {
		t.Fatalf("staged %q, %v", p, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x" {
		t.Fatalf("staged %q", b)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("an old stage stayed")
	}
	dp, err := (driver.SharedFile{Data: []byte("mem"), Name: "Note.txt"}).Stage(stage)
	if err != nil || filepath.Base(dp) != "Note.txt" {
		t.Fatalf("staged bytes %q, %v", dp, err)
	}
	if b, _ := os.ReadFile(dp); string(b) != "mem" {
		t.Fatalf("staged bytes = %q", b)
	}
}

func TestSaveRequestSaveTo(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(dst, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (driver.SaveRequest{Name: "out.txt", Path: filepath.Join(dir, "missing")}).SaveTo(dst); err == nil {
		t.Fatal("a save from a missing file succeeded")
	}
	if err := (driver.SaveRequest{Name: "out.txt", Data: []byte("new")}).SaveTo(dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Fatalf("saved %q", b)
	}
	if err := (driver.SaveRequest{Name: "out.txt", Path: filepath.Join(dir, "nowhere", "x")}).SaveTo(filepath.Join(dir, "nowhere", "y")); err == nil {
		t.Fatal("a save into a missing directory succeeded")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("a failed save left %v", entries)
	}
	staged, err := (driver.SaveRequest{Name: "Report.txt", Path: dst}).Stage(filepath.Join(dir, "stage"))
	if err != nil || filepath.Base(staged) != "Report.txt" {
		t.Fatalf("staged %q, %v", staged, err)
	}
	if b, _ := os.ReadFile(staged); string(b) != "new" {
		t.Fatalf("staged %q", b)
	}
}

func TestFilesRequestFilters(t *testing.T) {
	r := driver.FilesRequest{Types: []string{".zip", "application/pdf", "image/*"}}
	if types, any := r.MIMETypes(); any || !slices.Equal(types, []string{"application/zip", "application/pdf", "image/*"}) {
		t.Fatalf("types = %v, %v", types, any)
	}
	if _, any := (driver.FilesRequest{Types: []string{".nsgo-unknown"}}).MIMETypes(); !any {
		t.Fatal("an extension without a type filtered the picker")
	}
	exts, any := r.Extensions()
	if any || !slices.Contains(exts, "zip") || !slices.Contains(exts, "pdf") || !slices.Contains(exts, "heic") || !slices.Contains(exts, "svg") {
		t.Fatalf("extensions = %v, %v", exts, any)
	}
	if _, any := (driver.FilesRequest{Types: []string{"application/x-nsgo-unknown"}}).Extensions(); !any {
		t.Fatal("a type without extensions filtered the dialog")
	}
	if _, any := (driver.FilesRequest{}).Extensions(); !any {
		t.Fatal("no types filtered the dialog")
	}
}

func TestPickRequestEncodings(t *testing.T) {
	px := func(w, h Points) Size { return Size{Width: w, Height: h} }
	var r driver.PickRequest
	for _, c := range []struct {
		mime string
		size Size
		want driver.PickEncoding
	}{{"image/jpeg", px(4000, 3000), driver.PickKeep}, {"image/heic", px(400, 300), driver.PickJPEG},
		{"image/gif", px(400, 300), driver.PickKeep}} {
		if got := r.Encoding(c.mime, c.size); got != c.want {
			t.Errorf("%s: %v, want %v", c.mime, got, c.want)
		}
	}
	r.Format = driver.PickCurrent
	if r.Encoding("image/heic", px(400, 300)) != driver.PickKeep {
		t.Error("PickCurrent converts HEIC")
	}
	r.MaxDimension = 1000
	if r.Encoding("image/heic", px(4000, 3000)) != driver.PickJPEG || r.Encoding("image/png", px(4000, 3000)) != driver.PickPNG ||
		r.Encoding("image/png", px(400, 300)) != driver.PickKeep {
		t.Error("scaling encodings")
	}
	r.Quality = 0.5
	if r.Encoding("image/jpeg", px(400, 300)) != driver.PickJPEG {
		t.Error("a quality keeps JPEGs")
	}
	if r.ScaledSize(px(4000, 3000)) != px(1000, 750) || r.ScaledSize(px(300, 4000)) != px(75, 1000) ||
		r.ScaledSize(px(400, 300)) != px(400, 300) {
		t.Error("scaled sizes")
	}
	for _, c := range [][3]string{{"IMG_0042.HEIC", "image/jpeg", "IMG_0042.jpg"}, {"a.jpeg", "image/jpeg", "a.jpeg"},
		{"", "image/png", "image.png"}, {"photo", "image/webp", "photo.webp"}, {"notes.txt", "", "notes.txt"},
		{`C:\pics\b.PNG`, "image/png", "b.PNG"}} {
		if got := driver.PickedName(c[0], c[1]); got != c[2] {
			t.Errorf("PickedName(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestPopupMenu(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.tree.SetEnvironment(Environment{OS: OSMacOS, Idiom: IdiomDesktop})
	h.commit()
	var log []string
	cx.PopupMenu([]MenuItem{{Label: "Copy", OnSelect: func() { log = append(log, "copy") }},
		{Label: "More", Items: []MenuItem{{Label: "Deep", OnSelect: func() { log = append(log, "deep") }}}}},
		Point{X: 10, Y: 20}, func() { log = append(log, "closed") })
	it := command(h.commit(), driver.ItemPopupMenu)
	if it == nil || it.Point != (Point{X: 10, Y: 20}) || len(it.Menu()) != 2 || it.Menu()[1].Items[0].ID == 0 {
		t.Fatalf("popup = %+v", it)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventMenu, Count: it.Menu()[1].Items[0].ID})
	h.tree.Dispatch(driver.Event{Kind: driver.EventMenuClosed, Count: it.Count})
	h.tree.Dispatch(driver.Event{Kind: driver.EventMenuClosed, Count: it.Count})

	// A platform may report the item chosen after the menu closed.
	cx.PopupMenu([]MenuItem{{Label: "Late", OnSelect: func() { log = append(log, "late") }}}, Point{}, nil)
	late := command(h.commit(), driver.ItemPopupMenu)
	h.tree.Dispatch(driver.Event{Kind: driver.EventMenuClosed, Count: late.Count})
	h.tree.Dispatch(driver.Event{Kind: driver.EventMenu, Count: late.Menu()[0].ID})
	if log[len(log)-1] != "late" {
		t.Fatalf("log = %q", log)
	}
	log = log[:len(log)-1]

	// A second menu closes the first.
	cx.PopupMenu([]MenuItem{{Label: "A"}}, Point{}, func() { log = append(log, "first") })
	cx.PopupMenu([]MenuItem{{Label: "B"}}, Point{}, nil)
	if !slices.Equal(log, []string{"deep", "closed", "first"}) {
		t.Fatalf("log = %q", log)
	}

	// Phones have no context menus: closed runs at once.
	h.tree.SetEnvironment(Environment{OS: OSIOS, Idiom: IdiomPhone})
	h.commit()
	cx.PopupMenu([]MenuItem{{Label: "A"}}, Point{}, func() { log = append(log, "phone") })
	if command(h.commit(), driver.ItemPopupMenu) != nil || log[len(log)-1] != "phone" {
		t.Fatalf("log = %q", log)
	}

	// Nor has a web build that runs as macOS.
	h.tree.SetEnvironment(Environment{OS: OSMacOS, Idiom: IdiomDesktop, Simulated: true})
	h.commit()
	cx.PopupMenu([]MenuItem{{Label: "A"}}, Point{}, func() { log = append(log, "simulated") })
	if command(h.commit(), driver.ItemPopupMenu) != nil || log[len(log)-1] != "simulated" {
		t.Fatalf("log = %q", log)
	}
}

func TestWindowFrameAndLevel(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	cx.SetWindowFrame(WindowFrame{Height: 300, Width: -5, Animated: true})
	cx.SetWindowLevel(WindowLevelFloating)
	cx.OrderFront()
	cx.SetMenuBar(MenuBarAutoHide)
	var got []driver.WindowCommand
	for _, it := range h.commit().Items {
		if it.Kind == driver.ItemWindow {
			got = append(got, *it.Window())
		}
	}
	want := []driver.WindowCommand{{Action: driver.WindowSetFrame, Frame: WindowFrame{Height: 300, Animated: true}},
		{Action: driver.WindowSetLevel, Level: WindowLevelFloating}, {Action: driver.WindowOrderFront},
		{Action: driver.WindowSetMenuBar, MenuBar: MenuBarAutoHide}}
	if !slices.Equal(got, want) {
		t.Fatalf("commands = %+v", got)
	}
}

func TestAppearanceForcesDark(t *testing.T) {
	var cx *Scope
	var seen []bool
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node {
		cx = c
		c.Effect(func() { seen = append(seen, c.Env().Dark()) })
		return View{}
	})
	h.tree.SetEnvironment(Environment{Dark: false, OSVersion: OSVersion{Major: 17, Minor: 4}})
	h.commit()
	cx.SetAppearance(AppearanceDark)
	if it := command(h.commit(), driver.ItemAppearance); it == nil || it.Appearance != AppearanceDark {
		t.Fatalf("appearance item = %+v", it)
	}
	// The system turning light or dark changes nothing while forced.
	h.tree.SetEnvironment(Environment{Dark: true})
	h.tree.SetEnvironment(Environment{Dark: false})
	cx.SetAppearance(AppearanceDark)
	if command(h.commit(), driver.ItemAppearance) != nil {
		t.Fatal("the same appearance was sent again")
	}
	cx.SetAppearance(AppearanceSystem)
	h.tree.SetEnvironment(Environment{Dark: true})
	h.commit()
	if !slices.Equal(seen, []bool{false, true, false, true}) || cx.Env().Appearance() != AppearanceSystem {
		t.Fatalf("dark = %v", seen)
	}
	h.tree.SetEnvironment(Environment{OSVersion: OSVersion{Major: 17, Minor: 4}})
	if v := cx.Env().OSVersion(); !v.AtLeast(17, 0) || v.AtLeast(17, 5) || v.AtLeast(18, 0) || v.String() != "17.4" {
		t.Fatalf("version = %v", v)
	}
}

func TestQuit(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	cx.Quit()
	b := h.commit()
	if command(b, driver.ItemQuit) == nil {
		t.Fatalf("items = %+v", b.Items)
	}
}

func TestRestart(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	defer restarting.Store(nil)
	cx.Restart()
	if it := command(h.commit(), driver.ItemQuit); it == nil || !it.On || !Restarting() {
		t.Fatalf("restart's quit is %+v", it)
	}
}

func TestEnvironmentWindowCapabilities(t *testing.T) {
	var level, place []bool
	h := newHost(t, Size{Width: 100, Height: 100}, func(cx *Scope) Node {
		cx.Effect(func() { level = append(level, cx.Env().CanSetWindowLevel()) })
		cx.Effect(func() { place = append(place, cx.Env().CanPlaceWindows()) })
		return View{}
	})
	h.commit()
	h.tree.SetEnvironment(Environment{CanSetWindowLevel: true})
	h.commit()
	h.tree.SetEnvironment(Environment{CanSetWindowLevel: true, CanPlaceWindows: true})
	h.commit()
	if !slices.Equal(level, []bool{false, true}) || !slices.Equal(place, []bool{false, true}) {
		t.Fatalf("level = %v, place = %v", level, place)
	}
}

// TestEnvironmentWindowWorkspaces checks that Env.CanSetWindowWorkspaces follows the platform's environment, so a view reading it updates as it changes.
func TestEnvironmentWindowWorkspaces(t *testing.T) {
	var seen []bool
	h := newHost(t, Size{Width: 100, Height: 100}, func(cx *Scope) Node {
		cx.Effect(func() { seen = append(seen, cx.Env().CanSetWindowWorkspaces()) })
		return View{}
	})
	h.commit()
	h.tree.SetEnvironment(Environment{CanSetWindowWorkspaces: true})
	h.commit()
	h.tree.SetEnvironment(Environment{})
	h.commit()
	if !slices.Equal(seen, []bool{false, true, false}) {
		t.Fatalf("CanSetWindowWorkspaces = %v", seen)
	}
}

func TestFilesErrorNoFileChooser(t *testing.T) {
	err := filesError(driver.NoFileChooser)
	if !errors.Is(err, ErrNoFileChooser) || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("filesError(NoFileChooser) = %v, want ErrNoFileChooser wrapping ErrUnsupported", err)
	}
	if other := filesError("disk full"); errors.Is(other, ErrNoFileChooser) || other.Error() != "disk full" {
		t.Fatalf("filesError(other) = %v, want plain error", other)
	}
}

// RestartWith starts the program again with the arguments its function makes of those it started with, and a later Restart with them unchanged.
func TestRestartWith(t *testing.T) {
	var cx *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(c *Scope) Node { cx = c; return View{} })
	h.commit()
	var started []string
	start := func(args []string) error { started = args; return nil }
	defer restarting.Store(nil)
	defer restartArgs.Store(nil)

	launched := []string{"--nsgo-fps", "--log-level", "debug"}
	cx.RestartWith(func(args []string) []string {
		return slices.DeleteFunc(args, func(a string) bool { return a == "--nsgo-fps" })
	})
	if it := command(h.commit(), driver.ItemQuit); it == nil || !it.On || !Restarting() {
		t.Fatalf("restart's quit is %+v", it)
	}
	restarting.Store(&start)
	if err := StartAgain(launched); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(started, []string{"--log-level", "debug"}) {
		t.Fatalf("started again with %q", started)
	}
	if !slices.Equal(launched, []string{"--nsgo-fps", "--log-level", "debug"}) {
		t.Fatalf("the function changed the launch's own arguments to %q", launched)
	}

	cx.Restart()
	restarting.Store(&start)
	if err := StartAgain(launched); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(started, launched) {
		t.Fatalf("Restart after RestartWith started again with %q, want %q", started, launched)
	}

	// RestartWith(nil) keeps the launch arguments unchanged.
	cx.RestartWith(nil)
	restarting.Store(&start)
	if err := StartAgain(launched); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(started, launched) {
		t.Fatalf("RestartWith(nil) started again with %q, want %q", started, launched)
	}

	// Nil launch arguments, empty return, and special-character arguments pass through verbatim.
	special := []string{"", "--msg=hello world", `a"b\c`, "--", "--nsgo-fps"}
	cx.RestartWith(func(args []string) []string {
		return append(args, special...)
	})
	restarting.Store(&start)
	if err := StartAgain(nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(started, special) {
		t.Fatalf("RestartWith on nil launched started again with %q, want %q", started, special)
	}

	cx.RestartWith(func([]string) []string { return nil })
	restarting.Store(&start)
	if err := StartAgain(launched); err != nil {
		t.Fatal(err)
	}
	if len(started) != 0 {
		t.Fatalf("RestartWith dropping all args started again with %q, want empty", started)
	}
}
