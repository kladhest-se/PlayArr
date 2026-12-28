const field=document.querySelector('#server'),kind=document.querySelector('#kind')
const report=message=>document.querySelector('[role=alert]').textContent=message
async function start(){
 const [tab]=await browser.tabs.query({currentWindow:true,active:true})
 if(!tab?.url)throw Error('Allow access to this page in Safari, then reopen Add to PlayArr.')
 const source=new URL(tab.url)
 const video=/^(www[.]|m[.])?(youtube[.]com|youtu[.]be|(?:player[.])?vimeo[.]com|(?:clips[.])?twitch[.]tv)$/.test(source.hostname)
 if(source.protocol!=='https:'||source.username||source.password||(!video&&!/^(www[.])?(svtplay[.]se|tv4play[.]se|dr[.]dk|tv[.]nrk[.]no|areena[.]yle[.]fi)$/.test(source.hostname)))throw Error('Choose a supported video or creator page.')
 source.hash=''
 const id=source.searchParams.get('v')
 source.search=''
 if(video&&id)source.searchParams.set('v',id)
 document.querySelector('#source').textContent=source.href
 kind.selectedIndex=video?0:1
 field.value=(await browser.storage.local.get('server')).server||''
 document.querySelector('form').onsubmit=async e=>{
 e.preventDefault()
 try{
 const dest=new URL(field.value)
 if(!['https:','http:'].includes(dest.protocol)||dest.username||dest.password||dest.search||dest.hash)throw Error('Use a PlayArr web address without credentials or query parameters.')
 if(video&&kind.selectedIndex===1||!video&&kind.selectedIndex===0)throw Error('Choose a matching library type.')
 await browser.storage.local.set({server:dest.href})
 if(!dest.pathname.endsWith('/'))dest.pathname+='/'
 dest.hash=new URLSearchParams({add:source.href,kind:kind.selectedIndex===0?'Creators':kind.value}).toString()
 await browser.tabs.create({url:dest.href})
 window.close()
 }catch(err){report(err.message)}
 }
}
document.querySelector('form').onsubmit=e=>e.preventDefault()
start().catch(err=>report(err.message))
