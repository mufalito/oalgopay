---
name: OalgoPay
description: A self-hosted Blocknet payment gateway presented as an owned 2009–2011 satin software dialog — blue aero title bar, warm dialog body, bevelled silver controls, glossy lime primaries.
colors:
  gloss-lime: "#40661a"
  gloss-lime-light: "#b9e26e"
  gloss-lime-mid: "#557f22"
  gloss-lime-border: "#4a6d1c"
  gloss-lime-ink: "#22300a"
  pistachio-active-light: "#d9f2ab"
  pistachio-active: "#9ccc65"
  pistachio-active-deep: "#8bc34a"
  pistachio-active-soft: "#c3e88f"
  active-ink: "#1e2b00"
  aero-blue-light: "#4778b0"
  aero-blue: "#315e94"
  aero-blue-deep: "#2a507f"
  aero-blue-soft: "#3d6ca6"
  aero-border: "#2c4f76"
  desk-blue-light: "#7d9bbd"
  desk-blue: "#5a7595"
  desk-blue-deep: "#465e7a"
  dialog-shell-light: "#f7f6f1"
  dialog-body: "#f5f3ec"
  dialog-shell-deep: "#f1efe7"
  dialog-body-deep: "#ece9df"
  inset-well: "#ffffff"
  warm-border: "#a49d8c"
  warm-border-deep: "#96917f"
  ink: "#232b33"
  ink-2: "#3c4652"
  muted-ink: "#5d6673"
  button-ink: "#2c3846"
  button-ink-hover: "#1c2733"
  steel-sky: "#1f639e"
  signal-mint: "#2e9e5b"
  signal-butter: "#d97706"
  signal-rose: "#c0392b"
  code-well: "#20262e"
  code-well-ink: "#e9eef5"
  silver-light: "#fdfdfb"
  silver-mid: "#e9e7de"
  silver-deep: "#dddae0"
  silver-soft: "#efeee9"
  emblem-lime: "#aaff00"
typography:
  display:
    fontFamily: "Georgia, 'Times New Roman', serif"
    fontSize: "32px"
    fontWeight: 400
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Georgia, 'Times New Roman', serif"
    fontSize: "22px"
    fontWeight: 400
    letterSpacing: "-0.01em"
  title:
    fontFamily: "Georgia, 'Times New Roman', serif"
    fontSize: "20px"
    fontWeight: 400
  brand:
    fontFamily: "Georgia, 'Times New Roman', serif"
    fontSize: "20px"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.015em"
  body:
    fontFamily: "\"Lucida Grande\", \"Lucida Sans Unicode\", Verdana, Tahoma, sans-serif"
    fontSize: "13px"
    lineHeight: 1.58
  lead:
    fontFamily: "\"Lucida Grande\", \"Lucida Sans Unicode\", Verdana, Tahoma, sans-serif"
    fontSize: "13.5px"
    lineHeight: 1.62
  label:
    fontFamily: "\"Lucida Grande\", \"Lucida Sans Unicode\", Verdana, Tahoma, sans-serif"
    fontSize: "12px"
    fontWeight: 700
    letterSpacing: "0.06em"
  mono:
    fontFamily: "\"Consolas\", \"Monaco\", \"Liberation Mono\", \"Courier New\", monospace"
    fontSize: "12px"
rounded:
  window-top: "10px 10px 0 0"
  lg: "8px"
  md: "6px"
  control-sm: "5px"
  sm: "4px"
  pill: "12px"
  meter-track: "7px"
  full: "50%"
spacing:
  gutter: "18px"
  desk-shell-pad: "22px 22px 30px"
  pane-gap: "20px"
  section-stack: "30px"
  pane-pad: "20px 22px"
  body-pad: "22px 24px 20px"
  control-pad: "7px 14px"
  control-pad-sm: "4px 10px"
  well-pad: "5px 9px"
components:
  title-bar:
    backgroundColor: "{colors.aero-blue}"
    textColor: "{colors.inset-well}"
    rounded: "{rounded.window-top}"
    padding: "9px 18px"
  dialog-window:
    backgroundColor: "{colors.dialog-body}"
    textColor: "{colors.ink}"
    rounded: "{rounded.lg}"
    padding: "{spacing.desk-shell-pad}"
  button-primary:
    backgroundColor: "{colors.pistachio-active}"
    textColor: "{colors.active-ink}"
    rounded: "{rounded.md}"
    padding: "{spacing.control-pad}"
  button-primary-hover:
    backgroundColor: "#8cc84e"
    textColor: "{colors.active-ink}"
    rounded: "{rounded.md}"
    padding: "{spacing.control-pad}"
  button-silver:
    backgroundColor: "{colors.silver-light}"
    textColor: "{colors.button-ink}"
    rounded: "{rounded.md}"
    padding: "{spacing.control-pad}"
  button-silver-hover:
    backgroundColor: "{colors.inset-well}"
    textColor: "{colors.button-ink-hover}"
    rounded: "{rounded.md}"
    padding: "{spacing.control-pad}"
  button-silver-sm:
    backgroundColor: "{colors.silver-light}"
    textColor: "{colors.button-ink}"
    rounded: "{rounded.control-sm}"
    padding: "{spacing.control-pad-sm}"
  nav-seg-active:
    backgroundColor: "{colors.pistachio-active}"
    textColor: "{colors.active-ink}"
    padding: "6px 12px"
  input-well:
    backgroundColor: "{colors.inset-well}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "{spacing.well-pad}"
  code-well:
    backgroundColor: "{colors.code-well}"
    textColor: "{colors.code-well-ink}"
    rounded: "{rounded.sm}"
    padding: "13px 14px"
---

# Design System: OalgoPay

## Overview

**Creative North Star: "The Satin Dialog Window"**

OalgoPay is presented as a piece of desktop software the operator owns and runs beside their own Blocknet wallet, not as a hosted payment service they visit. The whole landing page is one satin window: a blue aero title bar carrying the wordmark and navigation, fused to a warm light-grey dialog body that holds the offer, the live payment demo, the developer drawers, the package blueprint, and the install bench as labelled panes inside the frame.

Chrome does the convincing. Bevelled silver controls with a hard top highlight, inset white wells you feel you could type into, glossy lime reserved for the one action that acts, Georgia headlines over small Tahoma-era UI text, and a single dark code well are enough to recognise the world at a glance. The dark-neon crypto landing — black ground, glowing accents, oversized type — is refused outright; contrast is instead earned the HyperCard way, with near-black ink on warm paper and saturated colour only where a state needs naming.

Density is part of the period signal: 12–13px operating text, 18–30px shell rhythm, and panes that read like labelled sheets in a desk drawer rather than marketing cards. Detail (API drawers, code slips, the package inspector) stays fully present inside the frame, subordinate to the install path.

**Key Characteristics:**

- One window, many labelled panes: title bar, dialog body, dossier sheet, clearing slip, filing-cabinet drawers, blueprint frame, nameplate, and bench card.
- Warm paper body (#f5f3ec) under cool steel-blue chrome (#315e94 title bar, #5a7595 desk), with 1px warm borders (#a49d8c).
- Gloss is functional: silver bevel for ordinary controls, pistachio-lime gloss only for primaries, active tabs, and lit status.
- Small, dense UI type (12–13px) with Georgia serif headlines (32px display) and a Consolas-family mono for routes, amounts, and logs.
- Every control is bevelled and shadowed; every well is inset. Nothing is flat.

## Colors

A warm-paper dialog body under steel-blue aero chrome, with olive-lime gloss spent only on actions and sky spent only on machine-readable text.

The shipped CSS carries three layers: `:root` variables (`--accent: #40661a`, `--accent-hi: #b9e26e`, `--accent-lo: #557f22`, `--accent-border: #4a6d1c`, `--accent-ink: #22300a`, `--sky: #1f639e`, `--mint: #2e9e5b`, `--butter: #d97706`, `--rose: #c0392b`), a satin-dialog override block, and a final detector/constrast pass. Values below are the final effective ones after those overrides; superseded base gradients (for example the steel-lavender `#aab4cd` masthead and `#b3bcd3` buttons) must not be reused.

### Primary

- **Gloss Lime (text and small accents)** (#40661a): `--accent` — link colour, italic headline emphasis, route chips, focus outline, wire-log text. Its hi/lo stops (`#b9e26e` / `#557f22`) build the pre-detector lime gradient; the final primary fill is the pistachio ramp below.
- **Pistachio Active** (#9ccc65, with `#d9f2ab` / `#8bc34a` / `#c3e88f`): the detector-pass gradient `linear-gradient(180deg, #d9f2ab 0%, #9ccc65 48%, #8bc34a 52%, #c3e88f 100%)` with border `#4a6d1c` and ink `#1e2b00`, applied to primary buttons and every active control. Hover on the primary brightens to `linear-gradient(180deg, #d4f29a 0%, #8cc84e 48%, #72ab3b 52%, #a9dc72 100%)`.
- **Emblem Lime** (#aaff00): only inside the inline SVG brand badge (stops `#dcff7d` / `#aaff00` / `#86d900` / `#b8ff26`), never as a CSS fill.

### Secondary

- **Aero Blue** (#315e94, range `#4778b0` → `#315e94` → `#2a507f` → `#3d6ca6`): the final title-bar gradient, border `#2c4f76`, white wordmark text. This is chrome, not content.
- **Steel Sky** (#1f639e): `--sky` — kicker, URI box, code in tables, blueprint tier labels (final `#2b5f8a` there), inspector layer chip. Machine-readable text only.

### Tertiary

- **Signal Mint** (#2e9e5b): confirmed state — candy-fill confirmed, confirmed LED.
- **Signal Butter** (#d97706): seen/confirming LED, pulsing.
- **Signal Rose** (#c0392b): expired state — candy-fill expired, expired LED.

### Neutral

- **Desk Blue** (#5a7595): page backdrop, final gradient `linear-gradient(180deg, #7d9bbd 0%, #5a7595 55%, #465e7a 100%)`, fixed attachment.
- **Dialog Shell** (#f7f6f1 → #f1efe7): `.desk-shell` gradient under the title bar, border `#6d7d90`.
- **Dialog Body** (#f5f3ec, `--surface`; deep `#ece9df`, `--surface-2`): dossier sheet, cabinet body, bench card, nameplate (final gradient `#f4f2ea` → `#eae7db`).
- **Inset Well** (#ffffff, `--surface-well`): inputs, QR well, dial box, code-slip surround, bench terminal.
- **Silver Control** (`#fdfdfb` → `#e9e7de` → `#dddae0` → `#efeee9`): detector-pass gradient for stamp pills, status badge, folder tabs, lang/mode/dial buttons; plain silver buttons use `#fdfdfd` → `#eaeae6` → `#dbdbd5` → `#eeeeeb`, border `#9a958a`.
- **Warm Border** (#a49d8c, `--border`; deep `#96917f`, `--border-hi`): 1px pane and control borders, dashed perforation rules.
- **Ink** (#232b33, `--text`; `#3c4652`, `--text-2`; muted `#5d6673`, `--muted`; button ink `#2c3846` → hover `#1c2733`): all reading text on the warm body.
- **Code Well** (#20262e, `--bg-deep`, ink `#e9eef5`): the one deliberate dark well, for code examples only.

### Named Rules

**The Gloss-Only-When-It-Acts Rule.** Lime gloss belongs to the primary action, the active tab or node, and lit confirmation states — never to decoration, backgrounds, or body text. The emblem's raw `#aaff00` appears only in the SVG badge; CSS primaries use the softened pistachio gradient (`#d9f2ab` → `#9ccc65` → `#8bc34a` → `#c3e88f`) so dark ink (`#1e2b00`) stays legible on top.

**The Warm Body, Cool Chrome Rule.** The dialog body and its wells stay warm and near-neutral (`#f7f6f1` → `#f1efe7` shell, `#f5f3ec` panes, `#ffffff` wells); only the title bar, desk backdrop, and blueprint grid go blue. If a new pane needs blue, it is chrome, not content.

**The Contrast-Over-Brand-Hex Rule.** Where the repo's raw brand hexes (`#aaff00`, `#38bdf8`, named in the CSS comment) would fail on the warm body, the shipped detector values win: steel sky `#1f639e` instead of `#38bdf8`, pistachio instead of raw lime. `#38bdf8` appears in no rule and must not be reintroduced as a fill.

## Typography

**Display / Body / Label-Mono Fonts:** Georgia, "Times New Roman", serif for every headline and the wordmark ("The Serif Says, Sans Operates Rule" below); "Lucida Grande", "Lucida Sans Unicode", Verdana, Tahoma, sans-serif for all operating UI text — Tahoma is fourth in the shipped stack, behind Lucida Grande, so period character comes from the stack, not a Tahoma-first declaration; "Consolas", "Monaco", "Liberation Mono", "Courier New", monospace for routes, amounts, logs, and stamp text.

### Hierarchy

- **Display** (Georgia, 400, 32px, line-height 1.15, letter-spacing -0.02em): the hero headline only; drops to 25px under 520px. Emphasis inside it is italic Georgia in gloss lime `#40661a`.
- **Headline** (Georgia, 400, 22px, letter-spacing -0.01em): section titles. **Title** (Georgia, 400, 20px): drawer titles. **Nameplate title** (Georgia, 400, 18px): nameplate and bench headings. **Brand** (Georgia, 700, 20px, line-height 1.1, letter-spacing -0.015em): the OalgoPay wordmark, white on aero blue with `text-shadow: 0 1px 2px rgba(20,40,70,0.45)`.
- **Body** (Lucida stack, 13px, line-height 1.58): page UI text. **Lead** (13.5px, line-height 1.62, `#3c4652`): hero lead paragraph.
- **Label** (Lucida stack, 700, 12px, letter-spacing 0.03–0.08em, mostly uppercase): kickers, field labels, ledger labels, ribbon bars. Representative token uses 0.06em.
- **Mono** (Consolas stack, 12px): stamp pills, route chips, status badges, `code-pre` at line-height 1.54, wire log at line-height 1.52. Mono is never body copy.

**The Serif Says, Sans Operates Rule.** Georgia carries every headline, section title, drawer title, and the wordmark; the Lucida/Tahoma-era sans stack carries everything you operate — nav, buttons, labels, body copy at 12–13.5px. Mono is reserved for anything the machine would print: routes, amounts, log lines, stamp pills.

## Layout

One centred window, 1060px maximum width, on a fixed steel-blue desk gradient. The sticky title bar (`.masthead`, 1060px, margin 18px auto 0, 10px top radius, 1px `#2c4f76` border, no bottom border) fuses directly into the dialog shell (`.desk-shell`, 1060px, padding 22px 22px 30px, 0 0 8px 8px radius), so the page reads as a single window frame; the inner title-bar row is 9px 18px padding with an 11px brand gap and 14px gaps.

Inside, sections stack at 30px (`margin-bottom: 30px`). The first viewport is a two-pane split: `.teller-window` grid `minmax(0, 1.08fr) minmax(0, 1fr)`, gap 20px — dossier sheet (offer, dial, hero actions, ledger facts) left, clipboard tray with the clearing slip right. Below: the filing-cabinet drawer grid (`1fr / 1.05fr`, gap 20px), the blueprint grid (`1.35fr / 0.85fr`, gap 18px), and the deploy split (`1fr / 1fr`, gap 20px). Pane padding is 20px 22px (cabinet, nameplate, bench), 22px 24px 20px (dossier body), 13px (clipboard tray), 18px (blueprint frame).

Breakpoints (max-width): 860px — all four grids collapse to one column, dial tabs go 4→2 columns, ledger facts stack; 680px — security rows go one column (`200px 1fr` above it); 640px — spec tables restack as blocks with the header hidden; 520px — slip top grid and security grid single-column, display headline 25px, title-bar padding 8px 12px. Density stays high at every width; nothing becomes a spacious marketing layout.

## Elevation & Depth

Depth is physical and short-range: a hard inset highlight on top, a dark drop below, and sunken wells. There is no ambient soft-shadow system.

**Shadow Vocabulary:**

- **Window drop** (`inset 0 1px 0 #ffffff, 0 12px 34px rgba(40,42,45,0.45)`): the `.desk-shell` dialog body, the largest shadow on the page.
- **Title-bar bevel** (`inset 0 1px 0 rgba(255,255,255,0.65), inset 0 -1px 0 rgba(20,40,70,0.35), 0 2px 10px rgba(40,42,45,0.3)`): the aero bar.
- **Raised pane** (`inset 0 1px 0 rgba(255,255,255,0.08), 0 8px 24px rgba(10,13,20,0.34)`): dossier sheet, cabinet body, clipboard tray, blueprint frame, nameplate, bench card (alpha varies 0.34–0.36 by rule).
- **Silver button** (`inset 0 1px 0 #ffffff, inset 0 -1px 0 rgba(0,0,0,0.08), 0 1px 2px rgba(35,43,51,0.25)`): ordinary gloss buttons; primary adds `inset 0 -1px 0 rgba(34,48,10,0.25)` and `0 1px 3px rgba(35,43,51,0.3)`. Active buttons sink: `inset 0 1px 3px rgba(10,13,20,0.5)` plus `translateY(1px)`.
- **Inset well, strong** (`inset 0 1px 3px rgba(10,13,20,0.45)` to `inset 0 1px 4px rgba(10,13,20,0.55)`): text inputs, QR well, bench terminal, code slip.
- **Inset well, detector pass** (`inset 0 1px 4px rgba(35,43,51,0.12)`): final value for `.dial-box`, `.clearing-slip`, `.code-slip`, `.inspector-plate`, all at 4px radius — softer than the base rules they override.
- **Meter track** (`inset 0 1px 4px rgba(10,13,20,0.65)`): the candy-track well.
- **Focus halo** (`0 0 0 2px rgba(95,150,31,0.22)` on inputs; global `:focus-visible` is `outline: 2px solid #40661a; outline-offset: 2px`).

### Named Rules

**The Bevel Is The Shadow Rule.** Depth is built from a 1px inset top highlight plus a short, dark drop (`0 1px 2px rgba(35,43,51,0.25)` on buttons, `0 12px 34px rgba(40,42,45,0.45)` on the whole window), never from soft ambient blur alone. A control without its top highlight has not been finished.

**The Inset Means Entry Rule.** Wells you read or type in — inputs, QR well, terminal, code slip — are sunken with `inset 0 1px 3px`/`4px` shadows; panes that merely sit in the window are raised. The detector pass softened the four demo panes to `inset 0 1px 4px rgba(35,43,51,0.12)` at 4px radius; keep that discipline.

## Shapes

Small, squared-off period radii, never larger than the window itself: title bar 10px 10px 0 0 fused to a shell with 0 0 8px 8px bottom corners; panes 8px (dossier, cabinet, tray, blueprint, nameplate, bench, colophon); controls 6px (gloss buttons, segmented group, dial box, slip, code slip surround); small controls 5px (dial buttons, mode switch, slip fields, blueprint nodes); wells and chips 4px (inputs, URI box, stamp pills, route chip, method tags at 3px); folder tabs 6px 6px 0 0 sitting 1px over the cabinet body; status badge pill at 12px; meter track 7px with 6px fill; enamel dots, LED bulbs, and nameplate rivets are full circles (`50%`, 7–9px).

Borders are 1px throughout: warm `#a49d8c`/`#96917f` on panes and wells, `#2c4f76` on the window frame, `#7f8fb7` on the desk-side meter track. Tear-off boundaries are perforated with `1px dashed #96917f` (ledger facts, slip controls, inspector head, wire-tape head). The blueprint frame carries a 20px × 20px grid (`rgba(43,123,187,0.16)` 1px lines) on `#dfe9f4`.

## Components

### Title Bar — the window's aero chrome

The sticky masthead is the signature: final gradient `linear-gradient(180deg, #4778b0 0%, #315e94 46%, #2a507f 54%, #3d6ca6 100%)`, 10px top radius, 34px lime SVG emblem (drop-shadow `0 1px 3px rgba(10,14,20,0.45)`), Georgia bold wordmark in white, and the segmented nav group. Inner padding 9px 18px.

### Gloss Buttons — bevelled silver, lime when it acts

Character: a physical dialog button — top-lit, bottom-shaded, slightly pressed when used. Shape 6px radius (5px small), padding 7px 14px (small 4px 10px), 12px bold sans, 1px border, text-shadow `0 1px 0 rgba(255,255,255,0.85)`. Silver: gradient `#fdfdfd → #eaeae6 → #dbdbd5 → #eeeeeb`, border `#9a958a`, ink `#2c3846`; hover brightens to white and takes the lime border `#4a6d1c`, ink `#1c2733`; active sinks 1px with an inset shadow; disabled is opacity 0.45. Primary: pistachio gradient (above) with dark ink `#1e2b00`; hover `linear-gradient(180deg, #d4f29a 0%, #8cc84e 48%, #72ab3b 52%, #a9dc72 100%)`.

### Segmented Navigation, Dial, and Mode Pills

Joined silver strips inside a 1px `#2c4f76` group (6px radius, overflow hidden): segment buttons 6px 12px with a right divider `#a7b0b8`; active segment takes the pistachio gloss. The four-tab use-case dial, three-pill slip mode switch, and language tabs reuse the same anatomy at 5px/4px radius; active dial/mode/lang controls take `#4a6d1c` border and pistachio fill. Folder tabs are filing-cabinet tabs (6px 6px 0 0, mono numeral in `#40661a`, active tab warming to `#f5f3ec` with a 2px lime inset top rule — before the detector pass recolours the active tab pistachio).

### Clearing Slip — the demo as an inset window pane

Signature component: a payment slip sunk into a blue-grey clipboard tray (`linear-gradient(180deg, #a3adc9 0%, #96a2c2 100%)`, a retained base rule). Inside: slip head on the warm bar gradient (`#f4f2ea → #e7e4d8`), mono route in `#40661a`, status badge (silver pill, 12px radius) with an 8px LED bulb — sky radial for pending, butter pulsing (`pulseLed` 1s alternate, opacity 0.55→1) for seen/confirming, mint for confirmed, rose for expired. QR sits in a white inset well (98px SVG). Confirmation is a segmented candy meter: 14px track (`#7f8fb7 → #8d9abe`, inset shadow), fill glossed `var(--accent-hi) → var(--accent) → var(--accent-lo)` with dark ticks every sixth, mint when confirmed, rose when expired, width transition 0.35s ease. Below, the wire-tape log is a white inset well with mono `#40661a` text.

### Inputs and Wells

Text entry is a white sunken well: 1px border `#a49d8c` with a blue-grey top border `#7f8fb7`, 4px radius, padding 5px 9px, mono 12px, `inset 0 1px 3px rgba(10,13,20,0.5)`; focus keeps the inset and adds `0 0 0 2px rgba(95,150,31,0.22)` with border `#40661a`. Read-only atomic/URI readouts reuse the well at smaller padding with sky or lime-tinted mono text.

### Code Slip — the one dark well

A silver-barred slip (7px 11px bar, warm detector gradient) over a dark well: `#20262e` background, `#e9eef5` text, 12px Consolas-family, line-height 1.54, padding 13px 14px. Everything else code-like (bench terminal, wire log) stays on white wells; this dark well is the exception that proves the period rule.

### Blueprint Nodes and Inspector Plate

Package nodes are raised silver plates (5px radius, 9px 11px padding, mono path + 12px role at 0.84 opacity, shadow `0 2px 6px rgba(10,13,20,0.32)`); hover takes a lime border and the retained blue-grey hover gradient; active takes pistachio gloss. The inspector plate is a warm raised sheet (6px radius, 16px 18px padding) with a dashed perforation head, lime mono path, and a white inset I/O well.

### Nameplate, Bench Card, and Colophon

The security nameplate is a riveted warm plate (8px radius, 20px 22px, four 9px radial rivets); its rows are ledger lines in the final pass — 200px label + text, 1px solid tans between, no card boxes. The bench card mirrors it as a sheet with a white inset terminal well and three numbered step buttons. The colophon footer is a warm silver strip (8px radius, final gradient `#f4f2ea → #e7e4d8`). Toasts are fixed bottom-right lime gloss pills (6px radius, `0 4px 16px rgba(10,13,20,0.45)`, 0.18s fade/slide).

## Do's and Don'ts

### Do:

- **Do** build new panes as labelled sheets inside the 1060px window frame, on `#f5f3ec` with a 1px `#a49d8c` border and 8px radius.
- **Do** use the final detector-pass gradients for active states (pistachio `#d9f2ab`/`#9ccc65`/`#8bc34a`/`#c3e88f`, ink `#1e2b00`) and the final title bar (`#4778b0` → `#315e94` → `#2a507f` → `#3d6ca6`) — the earlier steel-lavender gradients in the file are superseded.
- **Do** keep UI text at 12–13px and headlines Georgia at 18–32px; density is the period signal.
- **Do** give every button the silver bevel (top highlight, 6px radius, `0 1px 0 rgba(255,255,255,0.85)` text shadow) and every well an inset shadow.
- **Do** reserve lime gloss for the primary action and active states, with dark ink `#1e2b00` on top.

### Don't:

- **Don't** use raw `#aaff00` or `#38bdf8` as CSS fills — `#aaff00` is emblem-only and `#38bdf8` is in no shipped rule; use pistachio and steel sky `#1f639e`.
- **Don't** flatten controls, remove the top highlight, or swap in a modern shadow, pill button, or dark-neon crypto treatment.
- **Don't** introduce radii above 10px, type above 32px, or spacing outside the 18–30px shell rhythm.
- **Don't** set body copy in Georgia or mono, or headlines in the sans/mono stack — serif says, sans operates, mono prints machine output.
- **Don't** put a second lime primary in a section; one imperative per section, the rest silver.
