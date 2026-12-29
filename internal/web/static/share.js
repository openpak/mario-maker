// The public code and URL remain selectable without clipboard access.
const panel = document.querySelector('.share-course');
if (panel && navigator.clipboard?.writeText) {
  const text = panel.querySelector('textarea');
  const status = panel.querySelector('[role="status"]');
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'btn';
  button.textContent = 'Copy course details';
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(text.value);
      status.textContent = 'Copied';
    } catch {
      text.focus();
      text.select();
      status.textContent = 'Use Copy to copy the selected text.';
    }
  });
  status.before(button);
}
