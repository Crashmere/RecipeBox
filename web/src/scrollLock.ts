// Shared open-dialog counter so nested dialogs (e.g. photo preview inside log modal,
// or fullscreen Cooking Theater / Lightbox) keep body scroll locked until the last one closes.
let openModalCount = 0;
let savedBodyOverflow = "";

export function lockBodyScroll(): void {
  if (openModalCount === 0) {
    savedBodyOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  openModalCount++;
}

export function unlockBodyScroll(): void {
  openModalCount = Math.max(0, openModalCount - 1);
  if (openModalCount === 0) {
    document.body.style.overflow = savedBodyOverflow;
  }
}
