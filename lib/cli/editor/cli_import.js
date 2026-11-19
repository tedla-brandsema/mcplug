const inspectForm = document.querySelector('#cli-inspect');
const discoveryStatus = document.querySelector('#cli-discover-status');
inspectForm.addEventListener('submit', () => { discoveryStatus.hidden = false; });
window.addEventListener('pageshow', () => { discoveryStatus.hidden = true; });

const selectAll = document.querySelector('#cli-select-all');
if (selectAll) {
  const choices = [...selectAll.form.querySelectorAll('input[name=tool]')];
  const save = selectAll.form.querySelector('button[type=submit]');
  function updateSelection() {
    selectAll.textContent = choices.every(choice => choice.checked) ? 'Clear selection' : 'Select all';
    save.disabled = !choices.some(choice => choice.checked);
  }
  selectAll.addEventListener('click', () => {
    const checked = choices.some(choice => !choice.checked);
    for (const choice of choices) choice.checked = checked;
    updateSelection();
  });
  for (const choice of choices) choice.addEventListener('change', updateSelection);
  window.addEventListener('pageshow', updateSelection);
  updateSelection();
  selectAll.hidden = false;
}
