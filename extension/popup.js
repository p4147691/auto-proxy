const statusLine = document.getElementById('status');
chrome.proxy.settings.get({incognito: false}).then(({levelOfControl}) => {
  statusLine.textContent = ({
    controlled_by_this_extension: '켜짐',
    controlled_by_other_extensions: '다른 확장이 제어 중',
    controllable_by_this_extension: '꺼짐',
    not_controllable: 'Chrome 정책 또는 시스템이 제어 중'
  })[levelOfControl] || '상태 확인 불가';
}).catch(() => { statusLine.textContent = '상태 확인 불가'; });
document.getElementById('settings').addEventListener('click', () => {
  chrome.runtime.openOptionsPage().catch(() => { statusLine.textContent = '설정을 열 수 없어요.'; });
});
