// SPDX-License-Identifier: AGPL-3.0-only
package app

import "github.com/egoist/mygo/ui"

var discoveryWatermarks = [...]*ui.SVG{
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 120 180" fill="none" stroke="currentColor" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"><path d="M64 156c-16 0-26-10-26-24 0-16 14-26 28-26 16 0 26 11 26 25 0 16-14 27-32 25M66 162V32c0-14 14-22 20-12 6 10-8 26-26 40-18 14-34 28-34 50 0 22 18 36 40 36"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 120 160" fill="currentColor"><rect x="76" y="18" width="18" height="124" rx="4"/><rect x="54" y="18" width="8" height="124" rx="3"/><circle cx="32" cy="60" r="10"/><circle cx="32" cy="100" r="10"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 140 160" fill="currentColor"><ellipse cx="48" cy="124" rx="25" ry="17" transform="rotate(-18 48 124)"/><path d="M67 118V22h14v96z"/><path d="M74 22c24 8 44 26 42 52-10-18-24-26-42-30V22z"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 140 160" fill="currentColor"><path d="M44 18h14l-8 124H36zM88 12h14l-8 124H80zM20 56l96-14v14L20 70zM16 104l96-14v14L16 118z"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 140 150" fill="none" stroke="currentColor" stroke-width="12" stroke-linecap="round"><path d="M36 52c0-20 18-32 36-30 22 2 34 18 32 42-2 28-22 50-62 66"/><circle cx="38" cy="52" r="10" fill="currentColor" stroke="none"/><circle cx="118" cy="44" r="7.5" fill="currentColor" stroke="none"/><circle cx="118" cy="72" r="7.5" fill="currentColor" stroke="none"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 120 160" fill="none" stroke="currentColor" stroke-width="13.5" stroke-linecap="round" stroke-linejoin="round"><path d="M32 52c0-18 14-30 30-30 18 0 30 12 30 28 0 16-14 22-24 30-6 5-8 10-8 18"/><circle cx="60" cy="130" r="9" fill="currentColor" stroke="none"/></svg>`)),
}
