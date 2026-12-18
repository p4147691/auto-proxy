import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import vm from 'node:vm';
import * as lib from '../extension/rules.mjs';
const src=(await fs.readFile(new URL('../extension/options.mjs',import.meta.url),'utf8')).replace(/^[^\n]*\n/,'');
function open(mode, errors={}) {
 const log=[];
 const nodes=Object.fromEntries(['type','host','port','domains','apply','stop','settings','status','apply-helper'].map(name=>[name,{value:'',disabled:false,textContent:'',events:{},addEventListener(event,fn){this.events[event]=fn;}}]));
 const records={};
 const chrome={runtime:{sendMessage:async () => ({state:errors.helper||'listening'})},storage:{local:{
   get:async key=>({[key]:records[key]}),set:async o=>{log.push(['storage',o]);Object.assign(records,o);}
 }},proxy:{settings:{
   get:async()=>({levelOfControl:mode}),
   set:async options=>{log.push(['proxy',options]);if(errors.set)throw Error('Chrome error');mode='controlled_by_this_extension';},
   clear:async options=>{log.push(['clear',options]);mode='controllable_by_this_extension';}
 }}};
 const code=vm.runInNewContext(src,{...lib,chrome,document:{getElementById:id=>nodes[id]}});
 return {log,nodes,ready:new Promise(resolve => setImmediate(resolve)),apply:()=>nodes.settings.events.submit({preventDefault(){}}),stop:()=>nodes.stop.events.click(),helper:()=>nodes['apply-helper'].events.click()};
}
function fill(nodes,domains='example.test') {for(const [id,value] of Object.entries({type:'socks5',host:'127.0.0.1',port:'1080',domains}))nodes[id].value=value;}
test('startup does not change proxy; apply and clear affect only regular profile', async()=>{
 const ui=open('controllable_by_this_extension');
 await ui.ready; assert.deepEqual(ui.log,[]); assert.match(ui.nodes.status.textContent,/꺼짐/);
 fill(ui.nodes); await ui.apply();
 assert.deepEqual(ui.log.map(row=>row[0]),['storage','proxy','storage']);
 const options=ui.log[1][1];
 assert.equal(options.scope,'regular_only'); assert.equal(options.value.mode,'pac_script'); assert.equal(options.value.pacScript.mandatory,true);
 assert.match(ui.nodes.status.textContent,/켜짐/);
 await ui.stop(); assert.equal(ui.log[3][0],'clear'); assert.equal(ui.log[3][1].scope,'regular_only');
 assert.match(ui.nodes.status.textContent,/꺼짐/);
});
test('conflicting extension or enterprise policy is not overwritten',async()=>{
 for(const mode of ['controlled_by_other_extensions','not_controllable']){
  const ui=open(mode);await ui.ready;fill(ui.nodes);await ui.apply();assert.deepEqual(ui.log,[]);assert.match(ui.nodes.status.textContent,/변경하지 않았어요/);
 }
});
test('invalid input does not write a setting, and API failure does not claim success',async()=>{
 const ui=open('controllable_by_this_extension',{set:true});await ui.ready;fill(ui.nodes,' ');await ui.apply();assert.deepEqual(ui.log,[]);
 fill(ui.nodes);await ui.apply();assert.match(ui.nodes.status.textContent,/입력값은 저장했지만 새 설정을 적용하지 못했습니다/);assert.equal(ui.nodes.apply.disabled,false);
});

test('helper resolves host and port without user input',async()=>{
 const ui=open('controllable_by_this_extension');await ui.ready;
 ui.nodes.domains.value='example.test';await ui.helper();
 const row=ui.log.find(([kind])=>kind==='proxy');assert.ok(row);assert.match(row[1].value.pacScript.data,/SOCKS5 127.0.0.1:25487/);
 assert.equal(ui.nodes.port.value,'25487');assert.match(ui.nodes.status.textContent,/외부 연결은 별도/);
});
for(const reason of ['port_in_use','helper_missing','needs_profile','timeout']){
 test('helper '+reason+' does not modify browser routing',async()=>{
  const ui=open('controllable_by_this_extension',{helper:reason});await ui.ready;ui.nodes.domains.value='example.test';await ui.helper();assert.deepEqual(ui.log,[]);
 });
}
