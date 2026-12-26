#!/usr/bin/env python3
"""Write the SVG files in docs/brand, or with --check fail when one differs.

One unit is 4 on a 64-high canvas. The letters are IBM Plex Sans Bold (SIL OFL 1.1) as outlines,
fitted to the same grid; docs/brand/README.md lists the measures.
"""
import pathlib
import sys

OUT = pathlib.Path(__file__).resolve().parent.parent / "docs" / "brand"
INK, COBALT, COBALT_NIGHT = "#14171C", "#0F58EA", "#5B96FF"
PAPER, NIGHT, WHITE = "#F5F6F8", "#0F1216", "#FFFFFF"
GREY, GREY_NIGHT = "#5B636E", "#97A1AE"
SANS = "'IBM Plex Sans', -apple-system, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif"
MONO = "'IBM Plex Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace"
OVERVIEW_ALT = (
    "In your chart: the username and password of shop/database, and everything at shop/registry. "
    "In your vault: only the username. The rest is missing."
)
UNIT = 4
BRACE = [
    (6, 1), (6, 3), (5, 3), (5, 7), (4, 8), (5, 9), (5, 13), (6, 13),
    (6, 15), (2, 15), (2, 10), (1, 9), (1, 7), (2, 6), (2, 1)
]
BRACE_RIGHT = [(16 - x, y) for x, y in BRACE]
# A circle of radius 2 on (8, 7), on a foot as wide as the circle.
KEYHOLE = "M28 34.93A8 8 0 1 1 36 34.93L40 44H24Z"
LETTERS = [
    ("w", "M83.17 60 72 20H82.86L86.74 36.15L89.47 48.34H89.78L92.97 36.15L97.52 20H107.78L112.41 36.15L115.68 48.34H115.98L118.72 36.15L122.59 20H133L121.99 60H110.21L105.35 43.09L102.54 32.72H102.31L99.58 43.09L94.71 60Z"),
    ("e", "M157.03 60.9Q150.95 60.9 146.54 58.33Q142.13 55.77 139.81 51.41Q137.5 47.04 137.5 40.51Q137.5 33.66 139.74 29.15Q141.97 24.65 146.27 21.88Q150.57 19.1 156.58 19.1Q163.2 19.1 167.39 22.16Q171.58 25.22 173.54 29.65Q175.5 34.07 175.5 39.95V44H149.5V44.53Q149.5 47.97 151.67 49.98Q153.84 52 158.33 52Q161.9 52 164.11 50.74Q166.32 49.49 168.28 47.83L174.09 54.23Q171.34 57.31 166.93 59.1Q162.51 60.9 157.03 60.9ZM156.8 28Q154.52 28 152.89 28.93Q151.25 29.86 150.38 31.52Q149.5 33.17 149.5 35.45V36H163.5V35.38Q163.5 33.17 162.78 31.52Q162.05 29.86 160.57 28.93Q159.09 28 156.8 28Z"),
    ("l", "M200.5 60H195.92Q189.76 60 186.88 57.43Q184 54.85 184 49.77V4H196V52H200.5Z"),
    ("l", "M224.5 60H219.92Q213.76 60 210.88 57.43Q208 54.85 208 49.77V4H220V52H224.5Z"),
    ("h", "M232 60V4H244V26.59H244.43Q245.43 23.55 247.93 21.32Q250.43 19.1 254.86 19.1Q261.19 19.1 264.59 23.14Q268 27.18 268 34.75V60H256V35.67Q256 31.84 254.86 29.92Q253.71 28 250.79 28Q249.07 28 247.54 28.65Q246 29.3 245 30.61Q244 31.91 244 33.91V60Z"),
    ("e", "M295.53 60.9Q289.45 60.9 285.04 58.33Q280.63 55.77 278.31 51.41Q276 47.04 276 40.51Q276 33.66 278.24 29.15Q280.47 24.65 284.77 21.88Q289.07 19.1 295.08 19.1Q301.7 19.1 305.89 22.16Q310.08 25.22 312.04 29.65Q314 34.07 314 39.95V44H288V44.53Q288 47.97 290.17 49.98Q292.34 52 296.83 52Q300.4 52 302.61 50.74Q304.82 49.49 306.78 47.83L312.59 54.23Q309.84 57.31 305.43 59.1Q301.01 60.9 295.53 60.9ZM295.3 28Q293.02 28 291.39 28.93Q289.75 29.86 288.88 31.52Q288 33.17 288 35.45V36H302V35.38Q302 33.17 301.28 31.52Q300.55 29.86 299.07 28.93Q297.59 28 295.3 28Z"),
    ("a", "M360 60H353.32Q351.14 60 349.23 58.9Q347.32 57.8 346.19 55.65Q345.05 53.49 345.05 51.85V50.87L347.65 52.58H344.73Q343.77 56.67 340.68 58.78Q337.58 60.9 333.06 60.9Q326.77 60.9 323.38 57.48Q320 54.06 320 50.04Q320 45.81 322.21 42.62Q324.43 39.43 328.48 37.71Q332.53 36 337.74 36H344V33.72Q344 31.1 342.49 29.55Q340.98 28 337.43 28Q334.11 28 332.09 29.31Q330.07 30.62 328.7 32.28L321.61 26.77Q324.19 23.17 328.13 21.13Q332.08 19.1 338.26 19.1Q346.84 19.1 351.42 22.9Q356 26.7 356 33.24V52H360ZM344 44H338.57Q335.32 44 333.66 45.13Q332 46.26 332 48.45V49.58Q332 51.7 333.36 52.15Q334.72 52.6 337.21 52.6Q339.09 52.6 340.6 52.42Q342.11 52.25 343.06 51.37Q344 50.49 344 48.68Z"),
    ("d", "M392 60V53.48H391.64Q390.85 56.67 387.99 58.78Q385.14 60.9 381.46 60.9Q376.6 60.9 373.09 58.56Q369.58 56.22 367.79 51.55Q366 46.87 366 39.96Q366 33.05 367.79 28.41Q369.58 23.77 373.09 21.44Q376.6 19.1 381.46 19.1Q385.14 19.1 387.99 21.18Q390.85 23.25 391.64 26.52H392V4H404V60ZM385 52Q387.02 52 388.61 51.3Q390.2 50.6 391.1 49.24Q392 47.88 392 46.02V33.98Q392 32.12 391.1 30.76Q390.2 29.4 388.61 28.7Q387.02 28 385 28Q381.97 28 379.98 30.29Q378 32.58 378 36.47V43.53Q378 47.34 379.98 49.67Q381.97 52 385 52Z"),
]


def outline(points):
    return "M" + "L".join(f"{x * UNIT:g} {y * UNIT:g}" for x, y in points) + "Z"


BRACES = outline(BRACE) + outline(BRACE_RIGHT)


def path(d, fill):
    return f'<path d="{d}" fill="{fill}"/>'


def mark(braces, keyhole):
    return path(BRACES, braces) + path(KEYHOLE, keyhole)


def mark_mono():
    return path(BRACES + KEYHOLE, "currentColor")


def word(fill):
    return path(" ".join(d for _, d in LETTERS), fill)


def stacked(braces, keyhole):
    return (
        f'<g transform="translate(106 0) scale(2)">{mark(braces, keyhole)}</g>'
        f'<g transform="translate(-68 140)">{word(braces)}</g>'
    )


def text(x, y, value, fill, size=20, family=MONO, weight=400):
    return (
        f'<text x="{x}" y="{y}" fill="{fill}" font-family="{family}" font-size="{size}" '
        f'font-weight="{weight}">{value}</text>'
    )


def overview(ink, muted, accent, ground):
    rows = [
        (120, "shop/database", "username", True),
        (176, "", "password", False),
        (232, "shop/registry", "every field", False),
    ]
    parts = [
        "<style>.row{animation:look .5s both}@keyframes look{from{opacity:0}}"
        "@media(prefers-reduced-motion:reduce){.row{animation:none}}</style>",
        f'<rect x="1" y="1" width="638" height="286" rx="15" fill="{ground}" stroke="{muted}" '
        'stroke-opacity=".35" stroke-width="2"/>',
        text(32, 48, "In your chart", muted, 18, SANS),
        text(424, 48, "In your vault", muted, 18, SANS),
        f'<path d="M32 72H608" stroke="{muted}" stroke-opacity=".35" stroke-width="2"/>',
    ]
    for i, (y, name, field, held) in enumerate(rows):
        colour = ink if held else accent
        line = "" if held else ' stroke-dasharray="4 4"'
        parts += [
            text(32, y + 7, name, ink, weight=600) if name else "",
            text(204, y + 7, field, ink),
            f'<g class="row" style="animation-delay:{0.4 + 0.5 * i:g}s">',
            f'<path d="M352 {y}H404" stroke="{colour}" stroke-width="4"{line}/>',
            f'<g transform="translate(400 {y - 35})">{path(KEYHOLE, colour)}</g>',
            text(456, y + 7, "yes" if held else "missing", colour, 20, SANS, 400 if held else 700),
            "</g>",
        ]
    return "".join(parts)


def svg(box, content, label="wellhead"):
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{box}" role="img" aria-label="{label}">'
        f"{content}</svg>\n"
    )


def files():
    square, lockup, name, tall = "0 0 64 64", "0 0 408 64", "68 0 340 64", "0 0 340 204"
    preview = f'<g transform="translate(116 128)">{mark(PAPER, COBALT_NIGHT)}{word(PAPER)}</g>'
    return {
        "mark.svg": svg(square, mark(INK, COBALT)),
        "mark-night.svg": svg(square, mark(PAPER, COBALT_NIGHT)),
        "mark-mono.svg": svg(square, mark_mono()),
        "tile.svg": svg("-16 -16 96 96", path("M-16 -16H80V80H-16Z", COBALT) + mark(WHITE, NIGHT)),
        "wordmark.svg": svg(name, word(INK)),
        "wordmark-night.svg": svg(name, word(PAPER)),
        "lockup-horizontal.svg": svg(lockup, mark(INK, COBALT) + word(INK)),
        "lockup-horizontal-night.svg": svg(lockup, mark(PAPER, COBALT_NIGHT) + word(PAPER)),
        "lockup-horizontal-mono.svg": svg(lockup, mark_mono() + word("currentColor")),
        "lockup-stacked.svg": svg(tall, stacked(INK, COBALT)),
        "lockup-stacked-night.svg": svg(tall, stacked(PAPER, COBALT_NIGHT)),
        "overview.svg": svg("0 0 640 288", overview(INK, GREY, COBALT, PAPER), OVERVIEW_ALT),
        "overview-night.svg": svg("0 0 640 288", overview(PAPER, GREY_NIGHT, COBALT_NIGHT, NIGHT), OVERVIEW_ALT),
        "social-preview.svg": svg("0 0 640 320", path("M0 0H640V320H0Z", NIGHT) + preview),
    }


def main():
    expected = files()
    if "--check" not in sys.argv[1:]:
        for name, text in expected.items():
            (OUT / name).write_text(text)
        return 0
    found = {p.name for p in OUT.glob("*.svg")}
    differ = sorted(found ^ expected.keys())
    differ += [n for n in sorted(found & expected.keys()) if (OUT / n).read_text() != expected[n]]
    for name in differ:
        print(f"docs/brand/{name} differs from scripts/brand.py", file=sys.stderr)
    return 1 if differ else 0


if __name__ == "__main__":
    sys.exit(main())
