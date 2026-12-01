# Terminal images

OpenLeet can draw the Home logo with a terminal graphics protocol instead of
the pixel wordmark. Images are embedded in the binary; the app never downloads
an image or reads a runtime file path for the logo.

## Modes

| Mode | Protocol | Notes |
| :--- | :--- | :--- |
| `auto` | conservative detection | Explicit override first; Kitty/iTerm2/WezTerm detection, Unicode half-block fallback, ASCII last |
| `off` | wordmark | Keeps the existing block wordmark |
| `kitty` | Kitty graphics | PNG base64, stable image ID, 4096-byte chunks, targeted cleanup |
| `iterm2` | iTerm2 inline images | Inline PNG with cell dimensions |
| `sixel` | Sixel | Requires positive terminal cell metrics; otherwise falls back |
| `halfblock` | truecolor half blocks | Uses `▀` with top/bottom pixels and the theme background for transparency |
| `ascii` | printable luminance ramp | Works without Unicode graphics support |

## Configuration

- Settings → Appearance → Interface → **Home images** (`appearance.images`,
  default `auto`).
- Per-run override:

  ```bash
  openleet --images kitty
  openleet --images off
  ```

The CLI override is not saved to `config.json`.

## Detection

Auto detection is deliberately conservative:

- explicit `--images` / `appearance.images` wins;
- known Kitty and iTerm2 environments select native modes;
- WezTerm uses Kitty graphics;
- tmux disables automatic native modes and uses half-block or ASCII;
- no native protocol is selected when support is uncertain.

There is no terminal capability query yet, so automatic Sixel is unavailable.
An explicit `sixel` request requires positive injected cell metrics; without
them the renderer falls back to half-block or ASCII. The app never assumes an
8×16 cell.

## Placement and cleanup

A native block reserves exactly its reported columns and rows as real terminal
cells. The graphics sequence is emitted from the final reserved row with cursor
save, a relative move to the block origin, the protocol payload, and cursor
restore. Terminal text and width helpers must not truncate the payload.

Kitty images use a stable ID derived from the source ID. When a modal, toast, or
another screen covers Home, the image is suppressed and OpenLeet emits a
targeted delete for that ID (`a=d,d=I`). It never deletes all images. The image
resumes with a fresh render when Home is uncovered.

## Verification status

- Unit and protocol tests verify Kitty chunk completeness and PNG payloads,
  iTerm2 parameters, Sixel wrappers with injected metrics, half-block/ASCII
  cells, caching, targeted cleanup, and preservation through
  `uikit.PaintBackground`.
- Root exact-grid tests verify native payloads and cell geometry at 100×30,
  120×40, and 189×56.
- Native terminal protocols require manual receipts in a real terminal (Kitty,
  iTerm2, WezTerm, or a Sixel-capable terminal). VHS proves layout,
  half-block, and ASCII output only; it does not prove native protocol support.

The brand image lives at `assets/brand/openleet.png` and is embedded with
`assets.BrandFS`. Website screenshots remain WebP-only.
