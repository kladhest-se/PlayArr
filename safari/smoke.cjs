const vm=require('vm'),fs=require('fs'),assert=require('assert')
const script=fs.readFileSync("verified/Add to PlayArr.app/Contents/PlugIns/Add to PlayArr Extension.appex/Contents/Resources/popup.js",'utf8')
;(async()=>{
for(const host of ['www.youtube.com','www.svtplay.se','www.tv4play.se','tv.nrk.no','www.dr.dk','areena.yle.fi','vimeo.com','www.twitch.tv','invalid.example']){
 const els={},result=[],url='https://'+host+'/watch?utm_source=abc#t',server='https://nas.example/playarr'
 const doc={querySelector:q=>els[q]??={}}
 vm.runInNewContext(script,{URL,URLSearchParams,document:doc,window:{close(){}},browser:{tabs:{query:async()=>[{url}],create:async x=>result.push(x.url)},storage:{local:{get:async()=>({server}),set:async()=>{}}}}})
 await new Promise(resolve=>setImmediate(resolve))
 const kind=els['#kind'];kind.value=kind.selectedIndex?'TV Shows':'Content Creators'
 await els.form.onsubmit({preventDefault(){}})
 if(host==='invalid.example'){assert(!result.length);continue}
 const target=new URL(result[0]),params=new URLSearchParams(target.hash.slice(1))
 assert.equal(target.pathname,'/playarr/')
 assert.equal(params.get('add'),'https://'+host+'/watch')
 assert.equal(params.get('kind'),kind.selectedIndex?'TV Shows':'Creators')
}
console.log("8 hosts and one unsupported page passed")
})()
