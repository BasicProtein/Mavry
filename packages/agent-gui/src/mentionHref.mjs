export function safeMentionHref(href) {
  if (!href || isLocalAbsolutePath(href)) {
    return "";
  }
  return href;
}

function isLocalAbsolutePath(value) {
  return /^file:/i.test(value) || /^[A-Za-z]:[\\/]/.test(value) || /^\\\\/.test(value) || /^\\[^\\]/.test(value) || /^\//.test(value);
}
