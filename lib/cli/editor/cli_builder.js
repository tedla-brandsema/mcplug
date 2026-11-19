const draft = document.querySelector('#cli-draft');
const builder = document.querySelector('#cli-builder');
const jsonFields = document.querySelector('#cli-json');
const toggle = document.querySelector('#cli-toggle');
const message = document.querySelector('#cli-builder-status');
const inputRows = document.querySelector('#cli-inputs');
const argRows = document.querySelector('#cli-args');
const preview = document.querySelector('#cli-preview');
const samples = document.querySelector('#cli-samples');
const result = document.querySelector('#cli-argv');
const inputTemplate = document.querySelector('#cli-input-row');
const argTemplate = document.querySelector('#cli-arg-row');
const inputTypes = new Set([...inputTemplate.content.querySelectorAll('[data-field=type] option')].map(option => option.value));
const argsJSON = draft.elements.namedItem('args');
const inputsJSON = draft.elements.namedItem('inputs');

let args = [];
let inputs = [];
let pendingPreview;

function clearPreview() {
  pendingPreview?.abort();
  pendingPreview = undefined;
  result.hidden = true;
}

function syncDefinition() {
  argsJSON.value = JSON.stringify(args, null, 2);
  inputsJSON.value = JSON.stringify(inputs, null, 2);
  clearPreview();
}

function renderInputs() {
  inputRows.replaceChildren();
  for (const [index, input] of inputs.entries()) {
    const row = inputTemplate.content.firstElementChild.cloneNode(true);
    row.querySelector('details').open = Boolean(input.flag || input.optional);
    for (const field of row.querySelectorAll('[data-field]')) {
      const key = field.dataset.field;
      if (field.type === 'checkbox') field.checked = Boolean(input[key]);
      else field.value = input[key] ?? '';
      field.addEventListener('input', () => {
        if (field.type !== 'checkbox') input[key] = field.value;
        else if (field.checked) input[key] = true;
        else delete input[key];
        syncDefinition();
        renderArgs();
        renderSamples();
      });
    }
    row.querySelector('[data-remove]').addEventListener('click', () => {
      inputs.splice(index, 1);
      syncDefinition();
      renderInputs();
      renderArgs();
      renderSamples();
      (inputRows.children[index]?.querySelector('input') ?? document.querySelector('#cli-add-input')).focus();
    });
    inputRows.append(row);
  }
}

function renderArgs() {
  argRows.replaceChildren();
  const names = new Set(inputs.map(input => input.name).filter(Boolean));
  for (const [index, arg] of args.entries()) {
    const row = argTemplate.content.firstElementChild.cloneNode(true);
    const source = row.querySelector('select');
    const literal = row.querySelector('[data-literal]');
    const value = literal.querySelector('textarea');
    let missingOption;
    for (const name of names) {
      source.add(new Option('Input: ' + name, '${' + name + '}'));
    }
    function showReference(argument) {
      if (!argument.startsWith('${') || !argument.endsWith('}')) return false;
      const name = argument.slice(2, -1);
      if (!names.has(name)) {
        missingOption = new Option('Missing input: ' + name, argument);
        source.add(missingOption);
      }
      source.value = argument;
      value.value = '';
      literal.hidden = true;
      return true;
    }
    if (!showReference(arg)) value.value = arg;
    source.addEventListener('change', () => {
      const fixed = source.value === 'fixed';
      args[index] = fixed ? value.value : source.value;
      if (missingOption && source.value !== missingOption.value) {
        missingOption.remove();
        missingOption = undefined;
      }
      literal.hidden = !fixed;
      syncDefinition();
    });
    value.addEventListener('input', () => {
      args[index] = value.value;
      syncDefinition();
    });
    value.addEventListener('change', () => showReference(args[index]));
    for (const button of row.querySelectorAll('[data-move]')) {
      const destination = index + Number(button.dataset.move);
      button.disabled = destination < 0 || destination >= args.length;
      button.addEventListener('click', () => {
        [args[index], args[destination]] = [args[destination], args[index]];
        syncDefinition();
        renderArgs();
        argRows.children[destination].querySelector('select').focus();
      });
    }
    row.querySelector('[data-remove]').addEventListener('click', () => {
      args.splice(index, 1);
      syncDefinition();
      renderArgs();
      (argRows.children[index]?.querySelector('select') ?? document.querySelector('#cli-add-arg')).focus();
    });
    argRows.append(row);
  }
}

function renderSamples() {
  const previous = new Map([...samples.querySelectorAll('[data-sample]')].map(control => [
    control.dataset.sample, {value: control.value, included: control.dataset.optional === 'true' && !control.disabled},
  ]));
  samples.replaceChildren();
  for (const input of inputs) {
    if (!input.name) continue;
    const sample = document.createElement('div');
    const label = document.createElement('label');
    label.className = 'field';
    label.textContent = input.name;
    let control;
    if (input.type === 'boolean') {
      control = document.createElement('select');
      control.add(new Option('Choose a value', ''));
      control.add(new Option('True', 'true'));
      control.add(new Option('False', 'false'));
    } else if (input.type === 'string') {
      control = document.createElement('textarea');
      control.rows = 1;
    } else {
      control = document.createElement('input');
      control.type = 'number';
      if (input.type === 'number') control.step = 'any';
    }
    control.dataset.sample = input.name;
    control.dataset.optional = Boolean(input.optional);
    const prior = previous.get(input.name);
    control.value = prior?.value ?? '';
    control.addEventListener('input', clearPreview);
    label.append(control);
    if (input.description) {
      const help = document.createElement('small');
      help.textContent = input.description;
      label.append(help);
    }
    if (input.optional) {
      const include = document.createElement('label');
      include.className = 'cli-check';
      const check = document.createElement('input');
      check.type = 'checkbox';
      check.checked = prior?.included ?? false;
      include.append(check, 'Include ' + input.name);
      control.disabled = !check.checked;
      check.addEventListener('change', () => {
        control.disabled = !check.checked;
        clearPreview();
      });
      sample.append(include);
    }
    sample.append(label);
    samples.append(sample);
  }
}

function showBuilder() {
  let nextArgs, nextInputs;
  try {
    nextArgs = JSON.parse(argsJSON.value.trim() || '[]') ?? [];
    nextInputs = JSON.parse(inputsJSON.value.trim() || '[]') ?? [];
  } catch {
    return false;
  }
  if (!Array.isArray(nextArgs) || !nextArgs.every(arg => typeof arg === 'string')) return false;
  if (!Array.isArray(nextInputs) || !nextInputs.every(input => input && typeof input.name === 'string' &&
    inputTypes.has(input.type) && (input.description === undefined || typeof input.description === 'string') &&
    (input.optional === undefined || typeof input.optional === 'boolean') &&
    (input.flag === undefined || typeof input.flag === 'string') &&
    (input.flagStyle === undefined || ['', 'equals', 'switch'].includes(input.flagStyle)) &&
    Object.keys(input).every(key => ['name', 'type', 'description', 'optional', 'flag', 'flagStyle'].includes(key)))) return false;
  args = nextArgs;
  inputs = nextInputs;
  renderInputs();
  renderArgs();
  renderSamples();
  builder.hidden = false;
  preview.hidden = false;
  jsonFields.hidden = true;
  toggle.textContent = 'Edit JSON';
  message.hidden = true;
  return true;
}

function showJSON(note = '') {
  builder.hidden = true;
  preview.hidden = true;
  jsonFields.hidden = false;
  toggle.textContent = 'Use visual editor';
  message.textContent = note;
  message.hidden = !note;
  clearPreview();
}

toggle.addEventListener('click', () => {
  if (!builder.hidden) showJSON();
  else if (!showBuilder()) showJSON('Fix the argument or input JSON to open the visual editor.');
});

document.querySelector('#cli-add-input').addEventListener('click', () => {
  inputs.push({name: '', type: 'string'});
  syncDefinition();
  renderInputs();
  inputRows.lastElementChild.querySelector('input').focus();
});

document.querySelector('#cli-add-arg').addEventListener('click', () => {
  args.push('');
  syncDefinition();
  renderArgs();
  argRows.lastElementChild.querySelector('textarea').focus();
});

draft.addEventListener('input', clearPreview);
document.querySelector('#cli-show-argv').addEventListener('click', async () => {
  clearPreview();
  const request = new AbortController();
  pendingPreview = request;
  const body = new URLSearchParams(new FormData(draft));
  for (const control of samples.querySelectorAll('[data-sample]')) {
    if (!control.disabled) body.append('sample-' + control.dataset.sample, control.value);
  }
  let output;
  try {
    const response = await fetch('/cli-tools/preview', {method: 'POST', body, signal: request.signal});
    const data = await response.json();
    output = data.error ?? JSON.stringify(data.argv, null, 2);
  } catch {
    output = 'Could not preview this call. Reload the editor and try again.';
  }
  if (pendingPreview === request) {
    result.textContent = output;
    result.hidden = false;
    pendingPreview = undefined;
  }
});

document.querySelector('#cli-mode').hidden = false;
if (!showBuilder()) showJSON('Fix the argument or input JSON to open the visual editor.');
