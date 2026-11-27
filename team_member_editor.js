const memberEditor = document.getElementById('member-editor');
const editorRows = document.getElementById('editor-rows');
const editorStatus = document.getElementById('editor-status');
const editorSave = document.getElementById('editor-save');
const renameFrom = document.getElementById('rename-from');
const renameTo = document.getElementById('rename-to');
const editorReload = document.getElementById('editor-reload');
const editorCancel = document.getElementById('editor-cancel');
let editorData, editorController;
let editorInputs = [];
let editorSaving = false;
let editorConflict = false;

function closeMemberEditor() {
  editorController?.abort();
  if (memberEditor.open) memberEditor.close();
}
function editorChangeList() {
  return editorInputs.flatMap(({record, name, label}) => {
    const member = name.value.trim();
    const note = label.value.trim();
    return member === record.member && note === record.label ? [] : [{id: record.id, member, label: note}];
  });
}
function syncEditorControls() {
  editorSave.disabled = editorSaving || editorConflict || !editorChangeList().length;
  editorCancel.disabled = editorSaving;
}
function updateRenameOptions() {
  const previous = renameFrom.value;
  const names = [...new Set(editorInputs.map(({name}) => name.value.trim()).filter(Boolean))].sort((a,b) => a.localeCompare(b,'zh-CN'));
  renameFrom.replaceChildren(new Option('选择成员', ''), ...names.map(name => new Option(name, name)));
  if (names.includes(previous)) renameFrom.value = previous;
  document.getElementById('editor-rename').hidden = names.length === 0;
}
function renderMemberEditor(data) {
  editorRows.replaceChildren();
  editorInputs = data.keys.map(record => {
    const row = node('tr');
    const name = node('input', undefined, 'editor-input');
    const label = node('input', undefined, 'editor-input');
    name.value = record.member;
    label.value = record.label;
    name.maxLength = label.maxLength = 80;
    name.setAttribute('aria-label', record.key + ' 的成员显示名');
    label.setAttribute('aria-label', record.key + ' 的密钥备注');
    name.onchange = updateRenameOptions;
    const memberCell = node('td');
    const labelCell = node('td');
    memberCell.append(name);
    labelCell.append(label);
    const keyCell = node('td');
    keyCell.append(node('span', record.key, 'key-mask'));
    row.append(keyCell, memberCell, labelCell);
    editorRows.append(row);
    return {record, name, label};
  });
  document.getElementById('editor-table').hidden = !editorInputs.length;
  editorStatus.textContent = editorInputs.length ? '' : '暂无可编辑的密钥。首次记录到调用后会列在这里。';
  updateRenameOptions();
  syncEditorControls();
}
async function readMemberEditor() {
  editorController?.abort();
  const controller = new AbortController();
  editorController = controller;
  const key = currentTeamKey();
  editorData = null;
  editorInputs = [];
  editorConflict = false;
  editorReload.hidden = true;
  document.getElementById('editor-table').hidden = true;
  document.getElementById('editor-rename').hidden = true;
  renameTo.value = '';
  editorStatus.textContent = '正在读取成员…';
  syncEditorControls();
  try {
    const res = await fetch('__TEAM_MEMBERS_API__', {headers: teamHeaders(key), signal: controller.signal});
    if (!res.ok) throw new Error();
    const data = await res.json();
    if (controller.signal.aborted) return;
    editorData = data;
    renderMemberEditor(data);
  } catch {
    if (controller.signal.aborted) return;
    editorStatus.textContent = '暂时无法读取成员。';
    editorReload.hidden = false;
  }
}
async function saveMemberEditor(event) {
  event.preventDefault();
  const changes = editorChangeList();
  if (!editorData || !changes.length || editorSaving || editorConflict) return;
  const controller = editorController;
  editorSaving = true;
  editorStatus.textContent = '正在保存…';
  syncEditorControls();
  try {
    const res = await fetch('__TEAM_MEMBERS_API__', {
      method: 'POST',
      headers: {...teamHeaders(currentTeamKey()), 'Content-Type': 'application/json'},
      signal: controller.signal,
      body: JSON.stringify({revision: editorData.revision, changes})
    });
    if (controller.signal.aborted) return;
    if (res.status === 409) {
      editorConflict = true;
      editorReload.hidden = false;
      editorStatus.textContent = '成员已在别处更新，请重新读取后再编辑。';
      return;
    }
    if (res.status === 400) {
      editorStatus.textContent = '请检查显示名和备注，避免填入完整密钥。';
      return;
    }
    if (!res.ok) throw new Error();
    closeMemberEditor();
    selected = null;
    if (await loadReport()) statusEl.textContent = '成员已保存 · ' + statusEl.textContent;
  } catch {
    if (!controller.signal.aborted) editorStatus.textContent = '保存失败，请重试。';
  } finally {
    editorSaving = false;
    syncEditorControls();
  }
}
document.getElementById('edit-members').onclick = () => {
  memberEditor.showModal();
  readMemberEditor();
};
document.getElementById('editor-form').onsubmit = saveMemberEditor;
document.getElementById('editor-form').oninput = syncEditorControls;
document.getElementById('rename-member').onclick = () => {
  const oldName = renameFrom.value;
  const nextName = renameTo.value.trim();
  if (!oldName || !nextName || oldName === nextName) return;
  for (const {name} of editorInputs) {
    if (name.value.trim() === oldName) name.value = nextName;
  }
  renameTo.value = '';
  updateRenameOptions();
  renameFrom.value = nextName;
  syncEditorControls();
};
memberEditor.addEventListener('cancel', event => {
  if (editorSaving) event.preventDefault();
  else closeMemberEditor();
});
editorCancel.onclick = closeMemberEditor;
editorReload.onclick = readMemberEditor;
