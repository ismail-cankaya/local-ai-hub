// Penceredeki gerçek tıklama ve tuşları servise bildirir; betikle üretilen olay isTrusted değildir.
for (const kind of ['pointerdown', 'keydown']) {
  addEventListener(kind, (e) => { if (e.isTrusted) globalThis.hubHuman?.('') }, { capture: true, passive: true })
}
