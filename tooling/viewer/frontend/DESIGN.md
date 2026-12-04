---
version: alpha
name: Hive Viewer
description: Desktop workspace for reviewing captures, documents, and work history.
---

## Overview

The approved desktop examples are in the [viewer section](https://www.figma.com/design/ZxwYWNVSr6ljZfgPQqBSHj/HIVE?node-id=6-289). They use the existing dark theme and the neutral semantic tokens in `src/styles.css`. The frontend uses the installed ReUI and shadcn/ui components, including Frame, Badge, Button, Timeline, Dialog, Sheet, AlertDialog and Sonner; Lucide icons accompany visible or accessible labels. Below the desktop breakpoint, retain the existing composition.

The evidence summary puts captures before supporting documents. Each explicitly linked view chain has its own current revision and history; a first revision of another view does not replace it. Documents have independent revision chains. An open gallery or document remains on its selected snapshot until the reader chooses another revision.

## Hive

- **Library:** ReUI and shadcn/ui copied components, `base-nova` style and `@reui` registry from `components.json`. Base UI 1.9.0, Tailwind CSS 4.3.3, and Lucide React 1.55.0 from `pnpm-lock.yaml`.
- **Customization layer:** `src/styles.css` and the installed components in `src/components/reui/` and `src/components/ui/`.
- **Library tools:** ReUI skill and MCP registry.
- **Design file:** Figma · https://www.figma.com/design/ZxwYWNVSr6ljZfgPQqBSHj/HIVE?node-id=0-1
- **Product:** Operate mode for reviewing capture revisions and managing works across projects. Desktop starts dark. Screens and prose show scope and revision state with labels, not color alone.
- **Token roles:** `foreground` for main text on `background` and `card`; `muted-foreground` for secondary text; `border` for separators; `ring` for focus. See `src/styles.css` and the installed controls for each pairing.
- **Sources:** `components.json` at `e50927a9db4d3411b129ad322688fdf68aa164d5`; `src/styles.css` at `003f2687ec6bcb6edf23117ec84ae5acf4bc1925`.
- **Watch:** `src/styles.css`.
