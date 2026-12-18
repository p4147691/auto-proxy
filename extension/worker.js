const nativeName='com.autoproxy.windows';
let bridge=null;
let tail=Promise.resolve();
const allowed=new Set(['status','start','stop']);
function viaNative(command) {
  return new Promise(resolve => {
    let port;
    try {
      if (!bridge) {
        bridge=chrome.runtime.connectNative(nativeName);
        bridge.onDisconnect.addListener(() => { if (bridge===port) bridge=null; });
      }
      port=bridge;
    } catch {
      resolve({state:'helper_missing'});return;
    }
    const finish = result => {
      clearTimeout(timer);port.onMessage.removeListener(onMessage);port.onDisconnect.removeListener(onDisconnect);resolve(result);
    };
    const onMessage = reply => finish(reply && typeof reply.state==='string' ? {state:reply.state} : {state:'invalid_reply'});
    const onDisconnect = () => { void chrome.runtime.lastError;finish({state:'helper_missing'}); };
    const timer=setTimeout(() => { finish({state:'timeout'});if (bridge===port) bridge=null;port.disconnect(); },5500);
    port.onMessage.addListener(onMessage);port.onDisconnect.addListener(onDisconnect);
    try {port.postMessage({command});} catch {finish({state:'helper_missing'});}
  });
}
function send(command) {
  const response=tail.then(() => viaNative(command));
  tail=response.catch(() => {});
  return response;
}
chrome.runtime.onMessage.addListener((msg,sender,respond) => {
  if (sender.id!==chrome.runtime.id || !sender.url?.startsWith(chrome.runtime.getURL('')) || !allowed.has(msg?.helper)) return false;
  send(msg.helper).then(respond,()=>respond({state:'helper_missing'}));return true;
});
chrome.runtime.onInstalled.addListener(({reason}) => {
  if(reason==='install') chrome.runtime.openOptionsPage().catch(()=>{});
});
chrome.runtime.onStartup.addListener(async () => {
  try {
    const local=(await chrome.storage.local.get('autoProxyHelperEnabled')).autoProxyHelperEnabled===true;
    const active=(await chrome.proxy.settings.get({incognito:false})).levelOfControl==='controlled_by_this_extension';
    if(local&&active) await send('start');
  } catch {}
});
