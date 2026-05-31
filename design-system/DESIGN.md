# Design System: Odyssey Platform Console

> Category: Developer Tools & Operations
> Long-running AI task orchestration runtime. Void-black canvas, signal green accent, terminal-native ops console.

## 1. Visual Theme & Atmosphere

Odyssey is an operations control room for AI agents — a dark, focused environment where operators monitor, debug, and orchestrate long-running intelligent tasks. The design language is **technical control room with craft warmth**: deep carbon surfaces, a single green accent channel for signal, and warm neutral tones that prevent the dark theme from feeling clinical.

The interface communicates **state, traceability, and control** at every level. Every visual element exists to answer one question: "what is my system doing right now?" Data density is high but scannable — information is prioritized through luminance hierarchy, not color coding. The green accent (`#00d992`) is reserved exclusively for active states, signal indicators, and the most important interactive moments, like a heartbeat monitor on a surgical console.

The overall impression: **a mission control dashboard where AI tasks are visible, debuggable, and recoverable.** This is not a marketing site — it's an operator's instrument panel.

**Key Characteristics:**
- Carbon-black canvas (`#0d1114`) with warm-gray containment (`#344047`)
- Single-accent identity: Signal Green (`#46d98a`) for active states, progress, and go signals
- Amber (`#f1b24b`) for paused/warning states
- Coral (`#e8856b`) for failed/error states
- Typography: Inter for UI, SF Mono for code/data, system-ui for headings
- Dense but scannable information density — like a well-designed IDE or trading terminal
- Subtle grid background reminiscent of engineering graph paper
- State nodes as the primary visual metaphor — each task is a journey through known states

## 2. Color Palette & Roles

### Primary Accent
- **Signal Green** (`#46d98a`): The core runtime signal — active states, progress indicators, "go" signals, live indicators. Used surgically, never as surface fill.
- **Green Dark** (`#123a2a`): Background tint for active cards and highlighted rows. Used at low opacity behind green accent elements.
- **Green Border** (`rgba(70, 217, 138, 0.48)`): Border treatment for active/highlighted components.

### Status Colors
- **Amber** (`#f1b24b`): Paused states, warning signals, checkpoint-restored indicators.
- **Coral/Red** (`#e8856b` / `#f06d5f`): Failed states, error indicators, DLQ items, destructive actions.
- **Blue** (`#7bb7ff`): Info, links, knowledge version indicators, artifact references.

### Surface & Background
- **Deep Ink** (`#0d1114`): Primary page background — the canvas. A warm near-black.
- **Ink-2** (`#111417`): Sidebar and panel background. One step above the canvas.
- **Ink-3** (`#171c20`): Elevated surface — cards, dropdowns, modals.
- **Ink-4** (`#20272d`): Hover states, input backgrounds, secondary surface.

### Text & Content
- **Paper** (`#efe7d4`): Primary text — a warm off-white, not pure white. Reduces eye strain.
- **Paper-2** (`#d9cfb8`): Secondary text, metadata labels.
- **Muted** (`#a9b2ae`): Tertiary text, timestamps, placeholders, de-emphasized content.
- **Line** (`#344047`): Standard borders, dividers, containment lines — a warm medium gray.
- **Line Soft** (`rgba(239, 231, 212, 0.14)`): Subtle dividers, ultra-light borders for card separation.

### Semantic
- **Shadow** (`rgba(0, 0, 0, 0.34)`): Standard drop shadow for elevated elements.

### Background Patterns
- **Graph Paper Grid**: `linear-gradient(90deg, rgba(255,255,255,0.028) 1px, transparent 1px)` + `linear-gradient(0deg, rgba(255,255,255,0.02) 1px, transparent 1px)` — subtle engineering-grid background on the main canvas.
- **Ambient Glow**: `radial-gradient(circle at 80% 12%, rgba(70, 217, 138, 0.1), transparent 30rem)` — a faint green atmospheric glow in the corner of the viewport.

## 3. Typography Rules

### Font Family
- **Primary (UI)**: `Inter`, fallbacks: `ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`
- **Monospace (Code, Data)**: `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace`
- **Display (Headings)**: `system-ui` for native OS personality

### Hierarchy

| Role | Font | Size | Weight | Line Height | Letter Spacing | Notes |
|------|------|------|--------|-------------|----------------|-------|
| Page Title | Inter | 24px | 760 | 1.2 | normal | Top bar page title |
| Section Title | Inter | 18px | 800 | 1.2 | 0.02em | Panel headers, section labels |
| Card Title | Inter | 14px | 760 | 1.2 | normal | Node card titles, metric labels |
| Metric Value | Inter | 32px | 900 | 1 | -0.02em | KPI numbers, stat displays |
| Body | Inter | 13px | 400 | 1.5 | normal | Standard reading text |
| Body Small | Inter | 12px | 400 | 1.4 | normal | Metadata, timestamps |
| Label | Inter | 11px | 600 | 1.3 | 0.04em | Button text, tiny labels, uppercase tags |
| Code | SF Mono | 12-13px | 400 | 1.5 | normal | Event payloads, IDs, JSON |
| Code Small | SF Mono | 11px | 400 | 1.4 | normal | Tiny code references |
| Monospace Stat | SF Mono | 26px | 600 | 1 | normal | Large numbers in code contexts |

### Principles
- **Information density is controlled through luminance, not size**: Most UI text lives at 12-13px. Hierarchy comes from color (Paper → Paper-2 → Muted), not from scaling up.
- **Monospace for all machine-readable data**: Task IDs, event types, checkpoint IDs, timestamps, and JSON payloads are always in monospace — creating a visual distinction between human-readable labels and machine data.
- **Uppercase labels for panel headers**: Section titles use uppercase with letter-spacing, creating scannable category headers without size increases.

## 4. Component Stylings

### Sidebar
- Width: 260px fixed
- Background: Ink-2 (`#111417`)
- Border-right: 1px solid `#344047`
- Brand area: 18px padding, bottom border separator
- Navigation items: 44px min-height, 10px horizontal padding
- Active nav item: green accent border-left or background tint
- Task list items: card-style with status badge

### Top Bar
- Sticky, z-index above sidebar
- Background: Ink-2 with 86% opacity + backdrop blur(18px)
- Border-bottom: 1px solid `#344047`
- Padding: 14px 18px
- Contains: page title, action buttons, language switcher

### Cards & Containers
- Background: Ink-3 (`#171c20`)
- Border: 1px solid `#344047`
- Radius: 7-8px
- Padding: 14px
- Shadow: `0 18px 50px rgba(0,0,0,0.34)` for elevated cards
- Hover: subtle transform translateY(-1px) + border color shift

### Status Badges (Pills)
- Pill shape: border-radius 999px
- Min-height: 22px, padding: 0 7px
- Font: 11px, uppercase with letter-spacing
- **Running/Done**: `border-color: rgba(70, 217, 138, 0.48)`, `color: #46d98a`
- **Failed**: `border-color: rgba(240, 109, 95, 0.55)`, `color: #f06d5f`
- **Paused**: `border-color: rgba(241, 178, 75, 0.55)`, `color: #f1b24b`
- **Canceled**: `border-color: rgba(169, 178, 174, 0.55)`, `color: #a9b2ae`
- **Pending**: default border, muted text

### Buttons
- **Primary**: Signal Green background (`#46d98a`), Ink text (`#07120d`), 760 weight
- **Ghost**: Transparent background, `1px solid #344047`, text color inherit
- **Danger**: Coral background for destructive actions
- Padding: 0 12px, min-height: 36px
- Radius: 6px
- Hover: border-color transitions to green, subtle lift (translateY(-1px))
- Disabled: opacity 0.55, no cursor, no transform

### Inputs & Selects
- Background: `#0d1114` (Deep Ink)
- Border: 1px solid `#344047`
- Radius: 6px
- Text color: Paper (`#efe7d4`)
- Focus: border-color transitions to Signal Green
- Min-height: 36px

### Progress Meter
- Height: 10px
- Background: `#0b100e`, border: `1px solid #263129`
- Fill: `linear-gradient(90deg, #46d98a, #7bb7ff)`
- Border-radius: 999px
- Transition: width 220ms ease

### State Nodes (FSM Visualizer)
- Min-height: 148px
- Border: 1px solid `#2d3941`
- Background: `#11171b`
- **Done**: `border-color: rgba(70, 217, 138, 0.48)`, `background: #102017`
- **Active**: `border-color: #46d98a`, `box-shadow: inset 0 0 0 1px rgba(70, 217, 138, 0.42), 0 0 0 3px rgba(70, 217, 138, 0.08)`
- **Failed**: `border-color: #f06d5f`, `background: #241817`
- **Canceled**: `border-color: rgba(169, 178, 174, 0.55)`, `opacity: 0.82`
- **Waiting**: `opacity: 0.76`
- Avatar icons: 38px circle with colored bottom-half for role identification

### Event Timeline
- Event rows: grid 96px time column + content column
- Border-bottom: `rgba(52, 64, 71, 0.56)` separator
- Event type: 13px, 760 weight, Paper color
- Event payload: 11px monospace, Muted color

### Toast Notification
- Fixed center-bottom
- Background: Paper (`#efe7d4`), Ink text
- Border-radius: 6px
- Shadow: `0 12px 30px rgba(0,0,0,0.34)`
- Opacity transition for show/hide

### DLQ Items
- Container: Ink-3 background, 1px border, 6px radius
- Error text: monospace, 12px
- Action buttons: compact 30px height

## 5. Layout Principles

### Spacing System
- Base unit: 4px
- Scale: 4px, 6px, 8px, 10px, 12px, 14px, 16px, 18px, 20px, 24px, 34px, 48px, 72px
- Card internal padding: 14px
- Section vertical spacing: 14-18px
- Component gap: 8-10px between sibling cards/elements

### Grid & Layout
- App layout: CSS Grid, 3-column (260px sidebar | 1fr main | 360px right panel)
- Summary band: 4-column grid for KPI stats
- Node grid: `repeat(auto-fill, minmax(160px, 1fr))`
- Split views: `minmax(0, 1fr) minmax(300px, 0.62fr)`
- Responsive breakpoints: 1160px, 820px

### Whitespace Philosophy
- **Dense but not crowded**: Card padding is tight (14px) but not cramped. Information is concentrated.
- **Border-defined separation**: Borders (`1px solid #344047`) do the work of visual separation, not generous whitespace.
- **Hierarchy through luminance**: The most important information gets Paper text color; secondary gets Paper-2; tertiary gets Muted. This is how density is managed.
- **Scan-friendly layout**: Left-aligned labels, monospace data, consistent grid alignment — the operator's eye should find what it needs in under 2 seconds.

## 6. Depth & Elevation

| Level | Treatment | Use |
|-------|-----------|-----|
| Flat (Level 0) | No border, no shadow | Page background, inline elements |
| Contained (Level 1) | `1px solid #344047`, flat | Standard cards, panels, sidebar |
| Elevated (Level 2) | `1px solid #344047`, `0 18px 50px shadow` | Hero cards, modals, key metric displays |
| Active (Level 3) | Signal Green border or glow | Selected states, active nodes, running tasks |
| Overlay (Level 4) | Background overlay, high shadow | Modals, dialogs, dropdown menus |

## 7. Do's and Don'ts

### Do
- Use Deep Ink (`#0d1114`) as the base canvas — all surfaces build from this
- Reserve Signal Green (`#46d98a`) exclusively for active states and critical signals — never as surface fill
- Use the warm Paper palette (`#efe7d4`, `#d9cfb8`, `#a9b2ae`) for text hierarchy — warmth prevents clinical feel
- Use monospace for all machine-generated data: IDs, event types, timestamps, JSON
- Keep task state nodes compact with clear status indicators
- Use border treatment (1px → 2px, gray → green) to communicate importance
- Show empty states with clear guidance — never let an empty panel be confusing
- Tag every logical region with semantic HTML (`<aside>`, `<main>`, `<section>`, `<nav>`)

### Don't
- Don't use bright backgrounds — the entire identity lives on near-black ink surfaces
- Don't introduce unnecessary colors — the palette is green/amber/coral semantic system
- Don't use Signal Green on large surfaces or as card backgrounds — it's an accent
- Don't increase text sizes to create hierarchy — use luminance (Paper → Muted) instead
- Don't use heavy shadows as primary elevation — borders define containment first
- Don't use pure white (`#ffffff`) as default text — Paper (`#efe7d4`) is the standard
- Don't mix in decorative or serif fonts — the system is geometric sans + monospace
- Don't over-animate — state changes should use short stepped transitions (160-220ms)
- Don't let card borders disappear — every contained surface needs its `#344047` border

## 8. Responsive Behavior

### Breakpoints
| Name | Width | Key Changes |
|------|-------|-------------|
| Mobile | <820px | Single column, full-width cards, sidebar becomes collapsible |
| Tablet | 820-1160px | 2-column layout, right panel hidden |
| Desktop | >1160px | Full 3-column layout |

### Collapsing Strategy
- **App layout**: 3-column → 2-column (hide right panel) → 1-column (sidebar becomes top nav)
- **Node grids**: auto-fill minmax(160px) → minmax(120px) → 1-column
- **Summary band**: 4-column → 2-column → single row
- **Text sizes**: Maintain ratios but scale down proportionally on mobile

## 9. Agent Prompt Guide

### Quick Color Reference
- Page Background: "Deep Ink (#0d1114)"
- Panel Background: "Ink-2 (#111417)"
- Card Surface: "Ink-3 (#171c20)"
- Primary Border: "Line (#344047)"
- Signal Green: "#46d98a"
- Signal Green RGBA: "rgba(70, 217, 138, ...)"
- Amber: "#f1b24b"
- Coral/Red: "#e8856b / #f06d5f"
- Primary Text: "Paper (#efe7d4)"
- Secondary Text: "Paper-2 (#d9cfb8)"
- Muted Text: "#a9b2ae"

### Example Component Prompts
- "Create a state node card on Ink-3 (#171c20) with 1px solid #2d3941 border, 8px border-radius, 148px min-height. Use Paper (#efe7d4) for the node title and Muted (#a9b2ae) for the description."
- "Design an active task node with Signal Green (#46d98a) border, background tint #102017, and a subtle green box-shadow glow (0 0 0 3px rgba(70, 217, 138, 0.08))."
- "Build a progress meter with 10px height, dark background (#0b100e), and a green-to-blue gradient fill."
- "Create a KPI stat card with a large number (32px, 900 weight, Paper color) and a tiny label (11px, Muted color) below it."
- "Design the app layout as a 3-column CSS grid: 260px sidebar on Ink-2 (#111417), 1fr main content on Deep Ink (#0d1114), and 360px inspector panel on Ink-2."
