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
  for (const id of [...fields,'apply','stop','apply-helper']) if ($(id)) $(id).disabled = value;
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
    const hadHelper=(await chrome.storage.local.get('autoProxyHelperEnabled')).autoProxyHelperEnabled===true;
    if (!['controllable_by_this_extension','controlled_by_this_extension'].includes(before.levelOfControl)) {
      throw new Error('Chrome 정책 또는 다른 확장이 프록시를 제어 중입니다. 기존 설정은 변경하지 않았어요.');
    }
    await chrome.storage.local.set({[key]: {...safe, domains: safe.domains.join('\n')}});
    saved = true;
    await proxy.set({value:{mode:'pac_script',pacScript:{data,mandatory:true}},scope});
    await chrome.storage.local.set({autoProxyHelperEnabled:false});
    if (hadHelper) void chrome.runtime.sendMessage({helper:'stop'}).catch(()=>{});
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
  try {
    const hadHelper=(await chrome.storage.local.get('autoProxyHelperEnabled')).autoProxyHelperEnabled===true;
    await proxy.clear({scope});
    await chrome.storage.local.set({autoProxyHelperEnabled:false});
    if(hadHelper) void chrome.runtime.sendMessage({helper:'stop'}).catch(()=>{});
    await showState();
  }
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

$('apply-helper')?.addEventListener('click', async () => {
  if (busy) return;
  lock(true);
  try {
    const input={type:'socks5',host:'127.0.0.1',port:'25487',domains:$('domains').value};
    const safe=validate(input);
    const current=await proxy.get({incognito:false});
    if (!['controllable_by_this_extension','controlled_by_this_extension'].includes(current.levelOfControl)) {
      throw new Error('Chrome 정책 또는 다른 확장이 프록시를 제어 중입니다. 기존 설정은 건드리지 않았어요.');
    }
    msg('Windows 도우미 확인 중…');
    const {state}=await chrome.runtime.sendMessage({helper:'start'});
    if (state!=='listening') throw new Error(({
      helper_missing:'도우미를 설치하고 다시 눌러 주세요.',
      needs_profile:'설치 도우미에서 Proton 설정 파일을 선택해 주세요.',
      port_in_use:'다른 프로그램이 도우미 포트를 사용 중입니다. 기존 설정은 변경하지 않았어요.',
      timeout:'도우미 응답이 늦습니다. 기존 설정은 변경하지 않았어요.'
    })[state]||'도우미를 시작하지 못했어요. 기존 설정은 변경하지 않았어요.');
    await proxy.set({value:{mode:'pac_script',pacScript:{data:makePac(input),mandatory:true}},scope});
    const stateNow=await proxy.get({incognito:false});
    if (stateNow.levelOfControl!=='controlled_by_this_extension') throw new Error('이 확장이 Chrome 프록시를 제어하지 못했습니다.');
    await chrome.storage.local.set({autoProxyHelperEnabled:true,[key]:{...safe,domains:safe.domains.join('\n')}});
    for (const id of ['type','host','port']) $(id).value=input[id];
    msg('로컬 도우미 실행 · 선택 사이트에 적용했습니다. 외부 연결은 별도입니다.');
  } catch (error) { msg(error.message||'도우미 상태를 확인하지 못했어요.'); }
  finally { lock(false); }
});
