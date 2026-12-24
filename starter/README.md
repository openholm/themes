# starter

A small theme that uses every theme feature. It is the reference for new themes; the full contract (template names,
funcs, view methods) is `docs/theme-reference.md` of `openholm.com/core`. It takes part in the blog: it defines the page frame and
shows every blog page in its own look.

## What is in it

| Path | Shows |
|---|---|
| `theme.go` | The package: `//go:embed *` (the whole directory, Go sources included, so `openholm theme copy` keeps the Go logic), `themekit.New`, and the registrations in `register`. |
| `theme.json` | `id`, `version`, `requires` (core and **required** modules: `seo` is required here, optional in `default`), `optional` (`blog`, `organization`, `taxonomy`: the theme works with them and without), `presets`, `menus`, `settings` (a JSON Schema: `accent`, `layout`). |
| `templates/` | `page`, `404`, `empty`, the layout partials and `frame.html`. The page is one frame: seo head, accent header band, blocks. |
| `templates/frame.html` | `frame/start` (doctype → head with the seo head → header band → language switcher → open `<main>`) and `frame/end` (closes `<main>`, footer, document). `page` prints between them, and so does every page of the blog, which finds the pair with `defined`. Both are always defined together. |
| `modules/blog/blog.html` | The blog's pages in starter's look: `page/blog.index` and the category page (`blog/term-page`) with the category tree aside (`starter/category-tree`, the current category marked), `page/blog.post`, `page/blog.tag` and `page/blog.category` (one `blog/term-page`), `page/blog.author`. They sit in `modules/blog/` because they call the blog's templates, so they are parsed only when the blog is in the build. They open and close with the blog's `blog/start` and `blog/end` (which call the frame) and call its parts (`blog/cards`, `blog/pager`, `blog/jsonld`, `blog/term`, `blog/author`, `blog/card-h3`). |
| `modules/organization/footer.html` | `organization/footer`: the business in the footer from the template func `org` (the first location's address, phones and opening hours, else the business's phones). In `modules/organization/` because it calls `org`, so it is parsed only when the module is in the build; `layout/end` includes it under `.ModuleOn "organization"` and `defined`. Nothing shows on a site published by a person. |
| `blocks/starter-pricing.*` | A theme block: `.schema.json` (label + schema, `x-openholm-*` marks work as in module blocks; `x-openholm-text` counts on top-level properties only) and `.html` (`{{define "block/starter-pricing"}}`). Type names are unique build-wide, so the theme prefixes its own. |
| `starters/pricing-page.json` | A page starter: label, content type, ordered blocks. Every block must validate against the block schemas. |
| `i18n/*.json` | Strings read with `.T "key"`. |
| `assets/css/site.css` | Built at start into fingerprinted files; linked with `assetTag`. Its last section, "The blog", styles the blog's class names (the feed and the category tree, post cards, a post, tags, the author card and profile, the pager, the empty state and the `latest-posts` block), so the module's own markup (cards, pager, the block) needs no override. |
| `starter_test.go` | The theme's own test (left out by `openholm theme copy`). |

## Go side (`theme.go`)

- `r.PrepareBlock("starter-pricing", f)`: turns the block's fields into view data before the template runs. Here it
  counts the plans into `cols`.
- `r.DeriveSettings(f)`: adds values on top of the theme's settings. Here `accentInk`, the text colour that reads on
  the accent. Templates get both with `.Setting "theme.accent"` and `.Setting "theme.accentInk"`.
- Allowed imports: the standard library (no `net` except `net/url`, no `os`, `database/*`, `unsafe` and the like),
  `openholm.com/core/{module,theme,themekit}` and `openholm.com/modules/...`.

## Rules

- A module the theme cannot do without goes under `requires.modules`; its funcs and templates are then used anywhere
  (`{{ template "seo/head" . }}`, `renderBlocks`). A module the theme can do without goes under `optional`, and the
  templates that call its funcs live in `modules/<module>/` and are reached with `.ModuleOn` and `include`. The blog is
  the example: starter has no `blog` template outside `modules/blog/`, and without the module its pages simply never
  render.
- The page frame is two templates, `frame/start` and `frame/end`, defined together (theme reference, "The frame").
  A module that renders pages of its own (the blog) prints them between the two when the theme defines both, else as
  bare documents. `frame/start` reads `.Data.Translations` for the language switcher, which every page and every blog
  view has. A theme restyles the blog by CSS on the documented class names, or replaces a page by defining its chain
  name (`page/blog.index`, `page/blog.post`, …) and calling the module's parts, as `modules/blog/blog.html` does.
- Version the theme in `theme.json` by hand: patch = fix, minor = additive, major = breaking. Below 1.0 the minor is the
  breaking digit (`^0.1` allows `0.1.x` only): on `0.x` an additive change is a patch bump and a minor bump is
  breaking. The same holds for the module versions under `requires` (`"blocks": "^0.2"`).
- Settings hold theme-specific values only. The site's name, logo, icon and social links stay in the core settings.

## Copy to customise

```sh
openholm theme copy starter themes/mytheme --id mytheme
```

writes the theme into `themes/mytheme` (inside the site's Go module), renames the package and the id, names it
"Starter (copy)", and prints the `import` line and the `mytheme.New()` call for `main.go`.

Block type names are unique build-wide, and `starter` may stay in the build next to the copy. So `--id` also renames the theme's
own block types, those starting with `starter-`: `blocks/starter-pricing.*` become `blocks/mytheme-pricing.*`, with their
`{{define "block/mytheme-pricing"}}`, and the starters use the new type. The Go code is not rewritten: the command
prints a reminder for `theme.go`, where `r.PrepareBlock("starter-pricing", …)` must become `"mytheme-pricing"`. A copy
without `--id`, or a block type without the `starter-` prefix, collides with `starter` while both are compiled in:
rename it by hand or remove `starter.New()` from `main.go`.
