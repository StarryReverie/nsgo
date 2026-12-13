# Text view

`base/textview` is NSH's `TextView` (`nsh/docs/dev/text-view.md`): a document of Markdown, HTML or the app's own blocks, shown with `Text`, `View`, `Scroll` and `Image`. Read this before changing the document model, the parser, the parts or highlighting.

Finding text across views is [Text-level search](text-search.md)'s.

## Layers

| Package | What |
| --- | --- |
| `base/textview` | `Document` and its blocks and inlines, `Parse`, `ParseWith`, `MarkdownStream`, `ParseHTML`, `Extension`, and the unstyled `TextView`, styled by `Part` |
| `base/textview/highlight` | A `Highlighter` from chroma's lexers in NSH's light and dark palette, following the system's appearance |

Highlighting is its own package because chroma's lexers add about 4.5 MB to a binary, against about 0.3 MB for goldmark. Apps opt in with `Highlighter: highlight.New(cx)`. `textview` typesets no formulas and draws no diagrams: what draws a document's content is a plugin, so [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich) adds them as isolated subpackages — `nsgo-rich/formula` typesets formulas, about 6.5 MB natively with their font, and `nsgo-rich/diagram` draws Mermaid without pulling each other in (or the root `rich.Plugins()` enables both).

`highlight.New` keeps the last 64 blocks' tokens for the process, caches their light and dark `[]Highlight` slices so repeated reads share the same read-only backing slice without copying, scans cached entries newest-first for growing prefixes, and measures each language's lexing speed: a block is colored from the cache, lexed on the spot when its language should take under 2 ms, and otherwise shown plain, or with the colors of the block it grew from, and lexed on a goroutine whose result colors it again. This keeps lexing off the engine goroutine, as NSH's highlighter does with its blocking thread.

## Parsing

`Parse` reads Markdown with `base/textview`'s pure-Go CommonMark, GFM and footnote parser into `Document` values. The model is plain Go values, so apps build documents themselves and compare them with `reflect.DeepEqual`.

- Alerts are blockquotes whose first line is `[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]` or `[!CAUTION]`.
- Heading anchors are GitHub's slugs, made unique per document.
- Formulas are always on, as NSH's default: `$…$` and `$$…$$` in text, a `$$` fence on lines of its own and ```` ```math ```` fences read as `Math`.
- A pair of single dollars stays prose unless its TeX, one space dropped inside each end, neither starts nor ends with a space and no digit follows it, so prices stay text.
- TeX's own `\(…\)` and `\[…\]` are rewritten as dollars before parsing, outside code, as NSH's `latex.rs` does.
- Escapes and character references in text resolve as goldmark's HTML output resolves them.
- HTML inside reads as `ParseHTML` reads it.
- An HTML block that opens an element a later block closes (`<details>`, Markdown, `</details>`) holds the Markdown between them. So does a formatting tag in a paragraph (`<b>x *y*</b>`), as gpui-kit pairs them.
- Other paired tags read as one HTML fragment from the source between them.
- `ParseWith` takes NSH's `MarkdownOptions` as `Options`, their defaults as zero values: `NoMath`, `NoHTML` and `NoAlerts` turn formulas, HTML and alerts off, `Frontmatter` makes YAML front matter a `Custom` block "frontmatter", and `MDX` makes every element a `Custom` node named by its tag and `{expressions}` ones named "expression".
- `RepairStreaming`, which `Options.Streaming` applies before parsing, ports NSH's streaming repair in linear time (monotonic inline-code cursor, iterative trailing-marker stripping): it closes what the last block leaves open, completes half-typed closers (`**bold*`, `~~del~`, `` ``b`c` ``, `\[1\`), holds back a last line not yet ended whose meaning the next characters decide (a list marker or task box alone, digits that may become one, a line of `-` or `=`, a fence's opening line and the start of its closer, re-repairing what precedes a held fence), again after the inline repair, shows `[text]` at the end as its text while waiting for `(`, and opens no emphasis at a lone `*` inside a word of a script that spaces its words.
- It closes what the last block leaves open (emphasis, strikethrough, inline code, `$` and `$$` formulas, `\(` and `\[`) and shows unfinished links as their text.
- It drops unfinished images, footnote references and HTML tags, and completes a table's delimiter row (preserving trailing escaped pipes). A text ending inside a `$$` block needs nothing.
- Incremental parsing (`incrementalParser`, exposed for apps editing `Document` directly via `NewMarkdownStream(opts, ext...)` / `MarkdownStream.Update` / `Reset`) re-reads only the tail after settled top-level blocks on append-only growth, returning the exact `Document` that `ParseWith` produces:
  - A strict top-level fenced code block checkpoints its opening line (parsed once so info/meta unescaping, `math` conversion and `Language` extensions stay exact) and completed content lines, scanning only newly appended bytes on each update;
  - A strict top-level GFM pipe table checkpoints its header, alignments and completed `|`-prefixed body rows, parsing only newly appended rows;
  - A document containing link reference or footnote definitions keeps top-level block spans (`editState`), re-parsing only the changed region with the document's definitions attached and splicing unchanged `*sharedBlock` pointers around edits and appends;
  - Long static documents (> 64 KB) advance in 32 KB steps so parsing stays linear; `Options.MDX` and `:::` container extensions fall back to whole-document parsing.
- An `Extension` makes `Custom` nodes from a regular expression in text (`Pattern`), a fenced code language (`Language`), a `:::name` container (`Container`) or an HTML element (`Tag`).
- Containers are a goldmark block parser, so their content parses as the document does. A container inside another closes with fewer colons.

## HTML

`ParseHTML` ports NSH's `html/`, with `golang.org/x/net/html` in place of html5ever: both build the tree a browser builds, so unclosed and misplaced tags read as a browser shows them. The reader walks the body in block or inline context; runs of inline content between blocks become paragraphs, and blocks met inside inline content are lines of their own. Whitespace collapses as a browser collapses it, except in `<pre>`.

- What a reader does not show is skipped: metadata, scripts, styles, form controls, embedded media, and elements `hidden`, `aria-hidden="true"` or styled `display: none`, such as KaTeX's HTML beside its MathML.
- GitHub's own markup reads back as what it writes: alert `<div>`s, task list boxes, `language-*` classes of code, and `<math>` with a TeX annotation as `Math`.
- `<details>` is `Details`; `<u>`, `<mark>`, `<sup>`, `<sub>`, `<small>` and `<kbd>` have inline nodes of their own. A `<mark>` keeps the color its `color` attribute or `background-color` asks for. A `<span>` or `<font>` that asks for a color (a `<font>`'s `color`, or `color` and `background-color` in its style) or has `data-*` attributes is a `Span` keeping both, and an app reads its own markup from those attributes; other spans are their content.
- Depth is bounded at 256 and `colspan` at 64, since the input is untrusted.

## Rendering

- `TextView` parses incrementally in one memo (`incrementalParser` returning pointer-shared `*sharedBlock`s), then shows the blocks as rows of an `Each` keyed by position and kind. Each row keeps its `*sharedBlock` in a memo that checks pointer identity before falling back to deep comparison, so settled blocks cost an O(1) pointer check on every streamed update and only the growing tail changes.
- A row is built again only as its block's frame changes: the block without the content of its paragraphs', headings', tables', code blocks' and live custom blocks' texts, in quotes, lists and custom containers too. While the frame stays, those texts follow the block in place through `SpansFunc` (tables reconcile rows, cells and grid tracks in place through `Each` and memos; growing code blocks cache settled 256-line and 16-line chunks' spans in `codeParts` and keep their `CodeBlockActions` buttons mounted, reading the latest `CodeBlock` on press; and `RenderCustomLive` receives a reactive `live func() Custom` once all matching plugins return nil), and each gives an attachment the node its run before gave the one in its place, made of the same inline in the same parts (`keeper`), so core keeps their views: a growing paragraph's images do not load again, its formulas are not typeset again and the caret's animation runs on. Drawn blocks and what `RenderCustom` or `RenderCodeBlock` shows are built again as they change, and table actions as their content does; when `RenderCustomLive` returns nil, the row falls back to `RenderCustom` (or default container streaming) with its own frame memo.
- A row is a `Dynamic` of its frame: the part styles and the highlighter's colors, such as the system's appearance, restyle its texts in place.
- Paragraphs, headings, cells and code are each one `Text` with spans; links are spans with a press handler that calls `OnLinkPress`, then with `OpenLinks` opens a URL with a scheme through `Scope.OpenURL`. An image in no link reports its press with `OnImagePress`.
- Images show as blocks when a paragraph holds only images. In a line of text an image is an attachment: the size it asks for, else three quarters of a line tall.
- A plugin's `RenderMath` shows formulas as attachments, whose own view's `VerticalAlign` places them and whose span's `Content`, `$TeX$` or `$$TeX$$` on lines of its own, is what a copy takes: inline ones in their text, and a display one as a drawn block. Without one `Math` shows its TeX in `PartMath` or `PartMathBlock`.
- A plugin's `RenderCode` draws the code blocks of its `CodeLanguage`, in any case, as a drawn block whose copy is the block's fenced source; a block still streaming behind the caret shows as code until it is complete, so a reply's drawing does not flash its parse errors.
- A drawn block is an attachment centered in a text as wide as `PartDrawingScroll` at least, a sideways scroll that fills `PartDrawing` and takes the padding, as a code block's does, so its bar runs along the block's edge. An attachment lays out in unbounded space, so the block gives the scroll's tracked `Ref.ContentBox` width to what it draws through `BlockWidth`, which a formula wraps and a diagram fits to.
- An inline custom node shows through `CustomSpan` as a span, else through `RenderCustom` as an attachment, else as its content.
- A `Spoiler` shows as a bar in `PartSpoiler` with its text in the bar's color and its attachments unseen, until a press anywhere on it reveals it for as long as its text lives; `SpoilerTooltip` shows its reason. A text holding one follows its spans, as a streaming one does, so revealing it rebuilds them. Copies and selections take a hidden spoiler's text.
- `Selectable` makes the root a selection area, so one selection runs across the blocks, and `OnTextSelection` reports the selection (plain text, Markdown and HTML, sliced from each block's and text's `core.SelectionBlock` / `SelectionBlockFunc`, with decorative markers ignored). `Document.Markdown()` and `Document.HTML()` serialize a whole document through the same formatter.
- `StreamingCaret` is placed as an attachment after the last text of the last block, into quotes, lists and custom content, after a code block's code or in a table's last cell, else on a line after the last block, behind a pointer made once per view so the texts that follow their content keep its view. The caret tracks the trailing row reactively so earlier rows and list items stay mounted as new ones follow; only blocks that change form once complete (such as a drawn code block) rebuild when the caret moves on.
- `FadeIn` fades in the characters a view's texts gain after it shows, as FlowDown's renderer does: each text, from the funnel every text passes (`searched`), splits its new characters into spans of one opacity, each starting 14 ms after the one before and at most 160 ms behind its arrival, on an ease-out curve in 32 steps, read from a frame signal only while a fade is in flight. Fades are kept by the text's place, so a row made again as its frame changes keeps them, and the texts the view first shows do not fade. A span's `Style.Opacity` fades its colors in `core`, so every backend shows it without laying the text out again.
- `CodeBlockActions` are buttons in `PartCodeBlockHeader`; `CopyAction` copies the code and reports itself done for 1.6 seconds through `CodeBlockAction.Done`. `RenderTableActions` shows content above each table. `NoTableScroll`, `NoTableScrollbar` and `NoCodeBlockScrollbar` are NSH's scroll switches, and `NoDrawingScrollbar` hides a drawn block's scroll bar as `NoCodeBlockScrollbar` does a code block's.
- A `Plugin` holds an extension and what renders its nodes before `RenderCustom`, as NSH's `MarkdownPlugins` context does, and what draws code and formulas. A view takes its own `Plugins`, then those `Provide` gives every `TextView` below a scope; the first plugin that draws a node draws it.
- A disclosure's summary toggles it on press; its blocks are built each time it opens.
- A view in a `Search` (its field, else `ProvideSearch`'s) builds each text it searches with `SpansFunc` and a `Ref`, so a change of matches restyles the text in place: its view, and a selection in it, stays. Its attachments go behind pointers made once with the text (`pinned`), so their views, an image's native view, a formula and the streaming caret, stay too.
- Tables are one CSS grid in a horizontal `Scroll`. Each column is `minmax(floor, auto)`, the floor estimated from its text as NSH does. The grid is the scroll view's width and at least the floors' sum, so narrow views wrap cells, then scroll.

## Parts

A node with several parts merges `StyleOf`'s styles for each, then the app's `Styles` for each, later parts winning, so a typography passed as `StyleOf` gives way to `Styles`. `Classes` go under both, each part's in the same order; an inline part's span takes the classes of the parts around it too.

Where NSGo departs from NSH:

| NSH | NSGo | Why |
| --- | --- | --- |
| `classes` and `styles` objects by part's name | `Classes` and `Styles` maps and `StyleOf` by `Part` | A part is a constant, so a typography is one function of it |
| Typography in `nsh/base`'s `TextView` | Typography from the app | `base` has no look |
| `links="report"` or `"open"` | `OpenLinks` | Go's zero value is the default |
| Alert icon | Alert title text, and `PartAlertContent` around its blocks | The title takes the alert's color while the blocks keep the text's |
| `renderCustom` for inline nodes | `RenderCustom` as an attachment, or `CustomSpan` returning a span | A span keeps a link's press and the text's selection |
| `renderMath` with a `TextViewMath` | A plugin's `RenderMath` with the `Math` and whether it is display | Go functions take arguments, not a props object; formulas and diagrams are plugins as any other drawing is, so `textview` names neither |
| syntect and its feature flag | chroma in `base/textview/highlight` | Pure Go; linked only when used |

## Limits

Each span draws its own background, so nested inline content inside a mark or code (`<mark>x **y**</mark>`) shows a box per span, where NSH joins them into one. Superscripts and subscripts are smaller but sit on the baseline, since spans have no baseline offset. A disclosure's summary reports no expanded state to assistive technology. Anchors are reported, not scrolled to. Chroma's lexers cannot resume, so a growing block is lexed whole each time.
