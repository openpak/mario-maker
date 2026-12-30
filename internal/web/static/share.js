// Use the same public credit for selection, clipboard and the device picker.
// Never pass the current page URL, which may contain private query parameters.
const panel = document.querySelector('.share-course');
if (panel) {
  const text = panel.querySelector('textarea');
  const status = panel.querySelector('[role="status"]');
  const actions = panel.querySelector('.share-actions');
  const addAction = (label, action) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'btn';
    button.textContent = label;
    button.addEventListener('click', async () => {
      button.disabled = true;
      status.textContent = '';
      try {
        await action();
      } finally {
        button.disabled = false;
      }
    });
    actions.append(button);
  };

  if (navigator.share) {
    addAction('Share course', async () => {
      try {
        await navigator.share({text: text.value});
      } catch (error) {
        if (error?.name !== 'AbortError') {
          status.textContent = 'Sharing is unavailable. Copy the text above instead.';
        }
      }
    });
  }
  if (navigator.clipboard?.writeText) {
    addAction('Copy course details', async () => {
      try {
        await navigator.clipboard.writeText(text.value);
        status.textContent = 'Copied';
      } catch {
        text.focus();
        text.select();
        status.textContent = 'Use Copy to copy the selected text.';
      }
    });
  }
}
