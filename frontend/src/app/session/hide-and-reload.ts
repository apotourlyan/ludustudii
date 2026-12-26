// Hides the document, and reloads it, when nothing on screen can be kept
// (ADR 0070). The browser shows the old document until the new one arrives,
// which a slow server delays, so it's hidden first, whole: what renders
// outside the page, such as a dialog or a toast, goes too. A file of its
// own, so a test can replace it: a reload would end the test's page.
export function hideAndReload(): void {
  document.documentElement.hidden = true;
  window.location.reload();
}
