import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import {makePac,validate} from '../extension/rules.mjs';

const base = {type:'socks5',host:'127.0.0.1',port:'1080',domains:'example.test'};
const normal = validate({...base,domains:'Example.Test.\r\nexample.test\r\n another.test '});
assert.deepEqual(normal.domains,['example.test','another.test']);
for (const [name, change] of [
  ['raw URL', {host:'https://proxy.test'}], ['proxy injection',{host:'proxy.test; DIRECT'}],
  ['PAC injection',{domains:'example.test"; return "DIRECT"'}], ['wildcard',{domains:'*.example.test'}],
  ['empty rules',{domains:'\n'}], ['IP destination',{domains:'192.0.2.1'}],
  ['bad IP',{host:'192.0.2.999'}], ['overflow port',{port:'65536'}],
  ['credential endpoint',{host:'user:secret@proxy.test'}], ['invalid type',{type:'http'}],
  ['prototype type',{type:'constructor'}], ['large list',{domains:Array.from({length:101},(_,i)=>'d'+i+'.test').join('\n')}]
]) test('rejects '+name, () => assert.throws(() => makePac({...base,...change})));
const context=vm.createContext({});
vm.runInContext(makePac(base),context);
for (const [url,host,expected] of [
  ['https://example.test','example.test','SOCKS5 127.0.0.1:1080'],
  ['http://sub.example.test','sub.example.test','SOCKS5 127.0.0.1:1080'],
  ['https://example.test','EXAMPLE.TEST.','SOCKS5 127.0.0.1:1080'],
  ['https://notexample.test','notexample.test','DIRECT'],
  ['https://example.test.other.test','example.test.other.test','DIRECT'],
  ['file:///sample','example.test','DIRECT']
]) test('route '+host+' '+url,()=>assert.equal(context.FindProxyForURL(url,host),expected));
test('HTTPS proxy has no direct fallback',()=> {
  const c=vm.createContext({});
  vm.runInContext(makePac({...base,type:'https',host:'proxy.test',port:'443'}),c);
  assert.equal(c.FindProxyForURL('https://example.test','example.test'),'HTTPS proxy.test:443');
});
