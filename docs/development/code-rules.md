[Documentation](../README.md) › [Development](README.md)

# Code rules

These rules keep LookyLook light, safe and consistent. A change that breaks one needs a good reason, written down here.

## Code

- Go's standard library only, no other packages. Go 1.23 or newer.
- The page is plain JavaScript and CSS with no build step.
- What touches Windows lives in `win_*.go`. Everything else must compile on Linux and on a Mac.
- Names of JSON fields on disk are never changed.
- Never trim the working set to make memory look small. It causes the hitches this program exists to find.
- Be as light on memory as possible without losing a capability.
- After a change to the store or history, check that an older version's recordings still open, and that the previous version can still read the new ones. An update that fails goes back to it.
- Small version steps. The middle number goes up only for something really new.

## Page

- Text goes in with `textContent`, never `innerHTML`.
- The page talks only to its own server, and every change carries the `X-LookyLook` header.
- Every table uses `sortHead` and `sorted`. Every amount uses `amount()`.
- Everything has a right-click menu, made with `ctx()`.
- Orange means lag and nothing else, so no style and no chart colour uses it. A resource has the same colour on every page. Read it from the page, as in `var(--r-c)`, never as a fixed value.
- Things that are ranked use the same words everywhere: Important, Take a look, Worth knowing. Hardware has its own: Needs fixing, Could be better, Working.
- Sorting by a column turns grouping off.
- Every style has a dark and a light version. Both must pass the contrast check, and so must every set of chart colours on every style. Their colours are worked out from hues and never edited by hand.
- Archiving takes things off the lists, never off the record, and always offers Undo.
- Links between panels on the Board only filter. Moving a border moves everything on it, so rows stay level.
- The Board in Bare shares no code with the full page. A new reading that matters there has to be added to `ui/bare.js` too.

## Words

- Plain words, sentence case, no exclamation marks.
- Say what isn't known. A cause carries a confidence, an estimate carries a mark, and Tuning can say that it can't tell.
- Promise nothing that nobody has measured.

## Behaviour

- Suspicious things are flagged and explained, never blocked or closed.
- Nothing is sent anywhere unless the user presses for it or said yes to it. Pings, and the short test connection beside a lost one, are the exception, and one switch turns them off. Names, addresses and websites are taken out of a recording that is copied as text.
- Never ask for, store or use router credentials.
- A Tuning suggestion is a setting with a value, in a named program or page, with a source, and judged by something `compare.go` measures. The source stands next to it in `tune_items.go` or `tune_parts.go`. No cleaning, no buying, no cables. The risk is low or medium and always named. Tuning by the maker's own app or by a lower voltage is fine, memory timings by hand are not.
- Anything that leads into the BIOS starts with the BitLocker recovery key.

## Review before a page ships

Every window gets a review in three parts, naming friction points and fixes:

| Part | Asks |
| --- | --- |
| Don't Make Me Think | Is it clear at a glance what this is and what to do? |
| The Design of Everyday Things | Does it show what can be done, give feedback, and prevent mistakes? |
| Lean UX | Which assumption is the riskiest, and how can it be tested cheaply? |
