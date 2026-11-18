const search = document.querySelector('#tool-search');
if (search) {
  const input = search.querySelector('input');
  const table = document.querySelector('#tool-table');
  const rows = [...table.tBodies[0].rows];
  const count = document.querySelector('#selection-count');
  const noMatches = document.querySelector('#no-matches');
  const updateCount = () => {
    const selected = table.querySelectorAll('input[name="tool"]:checked').length;
    count.textContent = `${selected} selected`;
  };

  search.hidden = false;
  updateCount();
  table.addEventListener('change', updateCount);
  input.addEventListener('input', () => {
    const query = input.value.trim().toLowerCase();
    let matches = 0;
    for (const row of rows) {
      row.hidden = !row.cells[1].textContent.toLowerCase().includes(query);
      if (!row.hidden) matches++;
    }
    noMatches.hidden = matches !== 0;
    table.parentElement.hidden = matches === 0;
  });
}

const copy = document.querySelector('#copy-path');
if (copy && navigator.clipboard) {
  copy.hidden = false;
  copy.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(document.querySelector('#group-path').textContent);
      copy.textContent = 'Copied';
    } catch {
      copy.textContent = 'Copy unavailable';
    }
  });
}

document.querySelector('#delete-group')?.addEventListener('submit', event => {
  if (!window.confirm('Delete this tool group?')) event.preventDefault();
});
