---
fits: [theme-authoring-reference]
industries: [any]
character: plain reference look, one accent colour on the header band, Georgia serif, wide or narrow column, light only
setup: S
internal: true
---
## For the client
Not a client design. The reference theme for theme authors: a small theme that uses every theme feature (settings,
a block of its own, a starter, a Go step, the page frame, optional modules), meant to be read and copied when a new
theme is made.

## Gives
- A header band in the accent colour with the logo, the site name and a header menu up to three levels; a footer with
  the footer menu and the site name; a language switch on pages in two or more languages.
- A page template: optional cover image, title (unless a hero opens the page), then the blocks.
- Simple styles for the hero, picture and video blocks of the `blocks` module.
- One block of its own, a pricing row of up to 6 plans (name, price text, note), and one page starter that uses it.
- The page frame that blog pages are printed in, and its own blog pages: the feed and category pages with a
  category tree beside them, post, tag and author pages; they appear only when the blog is in the build.
- The business's address, phones and opening hours in the footer, when the organization module is in the build and
  the site is published by an organization.
- Theme settings: an accent colour (with a readable text colour computed for it) and a wide or narrow layout.
- 404 and "no content yet" pages; English and Ukrainian interface texts.
- A README that walks through each file as an example of the theme contract.

## Customisation
- Theme settings: the accent colour of the header band and links, and the layout width (wide or narrow).
- Fonts, the palette beyond the accent, dark mode and every other change need a copy of the theme and CSS or
  template work; the copy is the intended use.

## Limits
- Not designed for clients: plain styling, a serif system font, no dark mode, no icons, no scripts.
- The pricing block is text only: no payments, no plan comparison table, no highlighted plan.
- Only the blocks it styles are offered (theme.json `supports`: text, heading, list, picture, video, hero, section,
  cards, latest posts and its pricing block); the other general blocks (gallery, figures, timeline, facts, listing,
  quote, code, divider, button), forms and the `releases` block are not offered and not shown.
  Portfolio pages keep the module's plain markup.
- No 500 page of its own.
- Interface texts in English and Ukrainian only.

## Extension points
- `openholm theme copy starter` with `--id` (M): a new theme in the client's repo under its own id, its own block types renamed with it; the intended start of a new theme.
- `blocks/<type>.schema.json` with its template in such a copy (S): one more theme block, data only.
- `r.PrepareBlock` in the copy's `theme.go` (M): a block with a Go step that computes its data, as the pricing block counts its plans.
- `theme.json` `settings` with `r.DeriveSettings` in such a copy (S): more theme settings, or values computed from them.
- `modules/<module>/` templates in such a copy (M): pages of an optional module in the theme's look, as the blog's are.
