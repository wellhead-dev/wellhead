# Wellhead brand

The mark is a pair of braces, as in a template, around a keyhole. The braces are the code. The keyhole is the secret that still has to be filled in, so it has its own colour.

The SVG files are written by [`scripts/brand.py`](../../scripts/brand.py). Change the script and run
`mise run brand`, never edit an exported file. `mise run verify` fails when a file differs from it. The PNG
files are rendered from the SVG files with [resvg](https://github.com/linebender/resvg).

## Construction

One unit is 1/16 of the height of `mark.svg` (4 on its 64 canvas).

| | Units |
| --- | --- |
| Mark | 14 × 14, one unit clear on every side |
| Upright part of a brace | 3, the same as the stems of the letters |
| Keyhole | 4 × 6, a circle on a foot of the same width |
| Word height, base line to ascender | 14, the same as the mark |
| x-height | 10, level with the top of the keyhole |
| Foot of the bar in the e | level with the foot of the keyhole |
| Upright stems of l, h, a and d | 3 |
| Space between mark and word | 3 |
| Lockup | 100 × 14 |

Round letters pass the base line and the x-height by about 0.2 unit, as in the typeface. Without it they look too small.

The word is IBM Plex Sans Bold, converted to outlines and fitted to the grid. It is not the same as live text in that font, so always use the file.

## Colour

| Name | Hex | Role |
| --- | --- | --- |
| Ink | `#14171C` | mark and text on light |
| Cobalt | `#0F58EA` | keyhole and links on light, tile ground |
| Cobalt night | `#5B96FF` | keyhole and links on dark |
| Paper | `#F5F6F8` | light ground, mark and text on dark |
| Night | `#0F1216` | dark ground, keyhole on the tile |
| Grey | `#5B636E` | muted text on light |
| Grey night | `#97A1AE` | muted text on dark |

Measured contrast (WCAG 2): ink on paper 16.61, cobalt on paper 5.39, grey on paper 5.62, paper on night 17.36, cobalt night on night 6.48, grey night on night 7.18. Text needs 4.5, graphics 3.

## Type

IBM Plex Sans for text (400, 600, 700) and IBM Plex Mono for code. Both are SIL OFL 1.1.

## Which file

| File | Use |
| --- | --- |
| `lockup-horizontal` | the default |
| `lockup-stacked` | narrow or square spaces |
| `mark` | where the name is already in the text |
| `tile` | avatars and app icons |
| `social-preview` | the image of a shared link |
| `overview` | the picture at the top of the README |
| `-night` | on a dark ground |
| `-mono` | one colour, follows `currentColor` |

Show the mark and lockup at heights that divide by 16 (16, 32, 48, 64 px). Every upright and level edge of the braces then falls on a whole pixel. The smallest mark is 16 px, the smallest lockup 16 px high. Keep 3 units clear around both.

## Do not

- colour any part other than the keyhole, or swap the two colours
- put the light version on a dark ground
- stretch, rotate or outline it, or add a shadow or gradient
- set the word again in a font

## Licence

The files in this directory other than this page are [Apache-2.0](../../LICENSE), like the code. Section 6
of that licence grants no right to use the project's name or logo as your own. Using them unchanged to refer
to wellhead is fine.
