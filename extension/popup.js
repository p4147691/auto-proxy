const statusLine=document.getElementById('status');
async function refresh() {
  try {
    const {levelOfControl}=await chrome.proxy.settings.get({incognito:false});
    const useHelper=(await chrome.storage.local.get('autoProxyHelperEnabled')).autoProxyHelperEnabled===true;
    if (levelOfControl==='controlled_by_this_extension'&&useHelper) {
      const wait=setTimeout(()=>{statusLine.textContent='도우미 확인이 늦어지고 있어요.';},2000);
      try {
        const {state}=await chrome.runtime.sendMessage({helper:'status'});
        statusLine.textContent=state==='listening'?'도우미 실행 중 · 외부 연결은 별도':'도우미 연결 확인 필요';
      } finally { clearTimeout(wait); }
      return;
    }
    statusLine.textContent=({
      controlled_by_this_extension:'켜짐 · 기존 프록시',
      controlled_by_other_extensions:'다른 확장이 제어 중',
      controllable_by_this_extension:'꺼짐',
      not_controllable:'Chrome 정책 또는 시스템이 제어 중'
    })[levelOfControl]||'상태 확인 불가';
  } catch {statusLine.textContent='상태 확인 불가';}
}
void refresh();
document.getElementById('settings').addEventListener('click',()=>chrome.runtime.openOptionsPage().catch(()=>{statusLine.textContent='설정을 열 수 없어요.';}));
