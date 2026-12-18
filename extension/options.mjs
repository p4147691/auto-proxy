import {makePac,validate} from './rules.mjs';
const $ = id => document.getElementById(id);
const key = 'autoProxySettings';
const scope = 'regular_only';
const proxy = chrome.proxy.settings;
const fields = ['type','host','port','domains'];
let busy = true;

function msg(value) { $('status').textContent = value; }
function lock(value) {
  busy = value;
  for (const id of [...fields,'apply','stop']) $(id).disabled = value;
}
function currentInput() { return Object.fromEntries(fields.map(id => [id, $(id).value])); }

async function showState() {
  const effective = await proxy.get({incognito: false});
  const messages = {
    controlled_by_this_extension: '켜짐 · 이 확장이 Chrome 프록시 설정을 제어 중입니다.',
    controlled_by_other_extensions: '이 확장은 꺼져 있습니다. 다른 확장이 프록시 설정을 제어 중입니다.',
    not_controllable: 'Chrome 정책 또는 시스템이 프록시 설정을 제어하고 있어 바꿀 수 없습니다.',
    controllable_by_this_extension: '꺼짐 · 현재 Chrome의 기존 프록시 설정이 유지됩니다.'
  };
  msg(messages[effective.levelOfControl] || '프록시 적용 상태를 확인하지 못했습니다.');
  return effective;
}

$('settings').addEventListener('submit', async event => {
  event.preventDefault();
  if (busy) return;
  lock(true);
  let saved = false;
  try {
    const input = currentInput();
    const data = makePac(input);
    const safe = validate(input);
    const before = await proxy.get({incognito: false});
    if (!['controllable_by_this_extension','controlled_by_this_extension'].includes(before.levelOfControl)) {
      throw new Error('Chrome 정책 또는 다른 확장이 프록시를 제어 중입니다. 기존 설정은 변경하지 않았어요.');
    }
    await chrome.storage.local.set({[key]: {...safe, domains: safe.domains.join('\n')}});
    saved = true;
    await proxy.set({value:{mode:'pac_script',pacScript:{data,mandatory:true}},scope});
    const current = await showState();
    if (current.levelOfControl !== 'controlled_by_this_extension') {
      msg('입력값은 저장했지만 새 프록시 설정이 활성 상태가 아닙니다. 현재 Chrome 제어 상태를 확인하세요.');
    }
  } catch (error) {
    const prefix = saved ? '입력값은 저장했지만 새 설정을 적용하지 못했습니다: ' : '적용하지 못했습니다: ';
    msg(prefix + error.message);
  }
  finally { lock(false); }
});
$('stop').addEventListener('click', async () => {
  if (busy) return;
  lock(true);
  try { await proxy.clear({scope}); await showState(); }
  catch (error) { msg('해제 여부를 확인하지 못했습니다: ' + error.message); }
  finally { lock(false); }
});
(async () => {
  lock(true);
  try {
    const saved = (await chrome.storage.local.get(key))[key];
    if (saved) for (const id of fields) if (typeof saved[id] === 'string') $(id).value = saved[id];
    await showState();
  } catch (error) { msg('시작 오류: ' + error.message); }
  finally { lock(false); }
})();
