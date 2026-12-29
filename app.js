const $=id=>document.getElementById(id), modal=$('modal'), main=$('main')
let category="All",channels=[],view='Library',channel='',busy=false,previous='',timer
const esc=s=>String(s).replace(/[&<>"']/g,c=>'&#'+c.charCodeAt(0)+';')
const sourceByHost={'svtplay.se':'SVT Play','tv4play.se':'TV4 Play','tv.nrk.no':'NRK TV','dr.dk':'DRTV','areena.yle.fi':'Yle Areena','player.vimeo.com':'Vimeo','vimeo.com':'Vimeo','twitch.tv':'Twitch','clips.twitch.tv':'Twitch'}
const serviceNames=['SVT Play','TV4 Play','YouTube','NRK TV','DRTV','Yle Areena','Vimeo','Twitch']
const linkOnly=name=>['DRTV','Yle Areena','Vimeo','Twitch'].includes(name)
const image=v=>!v||v.URL?'':'https://i.ytimg.com/vi/'+v.ID+'/hqdefault.jpg'

const button=(act,title,css='')=>'<button class="'+css+'" data-act="'+act+'">'+title+'</button>'
const active=v=>['Queued','Downloading'].includes(v.Status)
const displayStatus=v=>v.Missing&&v.Status==='Available'?'Missing':v.Status
const tally=c=>c.Videos.filter(v=>v.Status==='Downloaded').length
modal.addEventListener('click',e=>{
 if(e.target===modal&&e.clientX<modal.getBoundingClientRect().left){
  if(modal.requestClose)modal.requestClose()
  else if(modal.dispatchEvent(new Event('cancel',{cancelable:true})))modal.close()
 }
})
document.addEventListener('click',e=>{
 const panel=$('addPanel')
 if(panel&&!panel.contains(e.target)&&!e.target.closest('dialog')){
  e.preventDefault();e.stopPropagation();panel.dismiss()
 }
},true)
const command=Command=>sys('libraryAction',{Command})
function notifySuccess(message){
 if($('notice').dataset.kind==='error'&&$('notice').textContent&&!timer)return
 clearTimeout(timer)
 const note=$('notice')
 note.textContent=message
 note.dataset.kind='success'
 timer=setTimeout(()=>{note.textContent='';note.style.color=''},3500)
}
function matchEditor(c){
 const wrap=document.createElement('details')
 wrap.innerHTML='<summary>Find metadata</summary><label>Search title<input type="search"></label><button type="button">Find matches</button><div role="status"></div>'
 modal.querySelector('[name=TVDB]').closest('label').before(wrap)
 const input=wrap.querySelector('input'),out=wrap.querySelector('div'),find=wrap.querySelector('button')
 input.value=c.Title
 input.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();find.click()}}
 find.onclick=async()=>{
 find.disabled=true;out.textContent='Searching…'
 try{
 const hits=await sys('matches',{ID:c.Kind,Name:input.value})||[]
 out.textContent=hits.length?'Choose a match to fill the IDs, then save.':'No matches'
 for(const hit of hits){
 const b=document.createElement('button')
 b.textContent=[hit.Name,hit.Year,hit.Exact?'Exact title':'Similar title',hit.TVDB?'TVDB '+hit.TVDB:'',hit.IMDb].filter(Boolean).join(' · ')
 b.onclick=()=>{
 for(const key of ['TVDB','IMDb','Year']){
 const field=modal.querySelector('[name='+key+']')
 if(field&&hit[key])field.value=hit[key]
 }
 out.textContent='Selected '+hit.Name+'. Check the remaining IDs before saving.'
 }
 out.append(document.createElement('br'),b)
 }
 }catch(e){out.textContent=e.message}finally{find.disabled=false}
 }
}
function externalLinks(c){
 const x=c.Details?.Externals||{}
 const links=[]
 if(/^tt\d+$/.test(x.IMDB))links.push(['IMDb','https://www.imdb.com/title/'+x.IMDB+'/'])
 if(x.TMDB>0)links.push(['TMDB','https://www.themoviedb.org/'+(c.Kind==='Movies'?'movie/':'tv/')+Number(x.TMDB)])
 if(x.TheTVDB>0)links.push(['TheTVDB','https://thetvdb.com/dereferrer/'+(c.Kind==='Movies'?'movie':'series')+'/'+Number(x.TheTVDB)])
 return links.map(([name,url])=>'<a target="_blank" rel="noopener" href="'+url+'">'+name+' ↗</a>').join(' · ')
}
function appearance(){
 const mode=localStorage.getItem('theme')||'Dark'
 document.body.classList.toggle('day',mode==='Light'||mode==='System'&&matchMedia('(prefers-color-scheme: light)').matches)
 document.body.dataset.accent=localStorage.getItem('accent')||'Cyan'
}
appearance()
matchMedia('(prefers-color-scheme: light)').addEventListener('change',appearance)
document.addEventListener('keydown',e=>{
 if(e.ctrlKey||e.metaKey||e.altKey||document.querySelector('dialog[open]')||e.target.closest('input,textarea,select,[contenteditable]'))return
 if(e.key==='/'){e.preventDefault();($('findSetting')||$('mediaQuery')||$('search')).focus()}
 if(e.key==='q')document.querySelector('nav [data-act="Queue"]')?.click()
 if(e.key==='h')document.querySelector('nav [data-act="Home"]')?.click()
})

function mapEpisode(c,v){
 const panel=document.createElement('details')
 panel.className='panel controls'
 panel.innerHTML='<summary>Episode mapping'+(v.Locked?' · Locked':'')+'</summary>'+ctl('Title','Episode title',v.Title)+ctl('Season','Season',v.Season,'number')+ctl('Episode','Episode',v.Episode,'number')+'<p>Changes stay locked during refresh. Existing files keep their names until you use Rename Preview.</p><div class="actions"><button data-op="map">Save episode</button>'+(v.Season?'<button data-op="season">Move season '+v.Season+' to this number</button>':'')+(v.Locked?'<button data-op="unlock">Unlock</button>':'')+'</div><p role="alert"></p>'
 panel.onclick=async e=>{
 const Op=e.target.dataset.op
 if(!Op)return
 const q={Channel:c.ID,Video:v.ID,Op}
 readFields(panel,q)
 if(Op==='season'&&!await ask('Renumber and lock all episodes in season '+v.Season+' as season '+q.Season+'? Episode titles and numbers stay unchanged.'))return
 try{await command(q);modal.close();await sync(true);notifySuccess(Op==='unlock'?'Unlocked for the next refresh':'Mapping saved')}catch(err){panel.querySelector('[role=alert]').textContent=err.message}
 }
 modal.append(panel)
}
function queueInfo(v){
 if(v.Status==='Queued')return v.Waiting&&v.Waiting!=='Retry scheduled'?v.Waiting:v.Hold?'Paused':v.NextTry?'Retry '+v.Attempts+' · '+displayTime(new Date(v.NextTry*1000)):''
 if(v.Status!=='Downloading')return ''
 if(v.Hold)return 'Paused'
 const t=v.Transfer
 return [v.Stage||'Downloading',t?.Speed?rateText(t.Speed):'',t?.ETA?'ETA '+Math.floor(t.ETA/60)+'m '+t.ETA%60+'s':''].filter(Boolean).join(' · ')
}
const rateText=n=>n<1048576?Math.round(n/1024)+' KiB/s':bytes(n)+'/s'
function queueButtons(v){
 if(view!=='Queue')return ''
 if(v.Status==='Downloading')return v.Hold||!v.Stage||v.Stage==='Downloading'?button(v.Hold?'resume':'hold',v.Hold?'Resume':'Pause')+arrUI.more(button('stop','Cancel','danger')):''
 return button(v.Hold?'resume':'hold',v.Hold?'Resume':'Pause')+arrUI.more(button('first','Move to top')+button('cancel','Cancel','danger'))
}
let overview,overviewTime=0
function storageByLibrary(){
 const used=new Map()
 for(const c of channels){
  const kind=c.Single?'Direct downloads':c.Kind||'Creators'
  const total=c.Videos.reduce((a,v)=>a+(v.Status==='Downloaded'?v.Bytes||0:0),0)
  used.set(kind,(used.get(kind)||0)+total)
 }
 return Array.from(used,([kind,n])=>line(esc(kind),bytes(n))).join('')
}
function homeCard(c,v){
 const img=v?.Thumb||cover(c),title=v?.Title||c.Title
 const key=v&&positionKey(c,v)
 const pos=v?Number(localStorage.getItem(key)):0
 const length=v?Number(localStorage.getItem(key+'.length'))||v.Duration:0
 const attrs=v&&v.LocalRevision?`data-direct="${esc(c.ID)}" data-track="${esc(v.ID)}"`:`data-act="open" data-c="${esc(c.ID)}"`
 return `<button type="button" class="wideCard" ${attrs} title="${esc(title)}"><span class="art" aria-hidden="true">${esc(service(c))}${img?`<img loading="lazy" alt="" src="${esc(img)}">`:''}</span><small>${esc(v?c.Title:service(c))}</small><b>${esc(title)}</b>${desk.remaining(pos,length)}</button>`
}
function home(pairs,today,end){
 let ongoing=pairs.filter(([c,v])=>v.Status==='Downloaded'&&v.LocalPath&&Number(localStorage.getItem(positionKey(c,v)))>0)
 const last=([c,v])=>Number(localStorage.getItem(positionKey(c,v)+'.last'))
 ongoing.sort((a,b)=>last(b)-last(a))
 const seen=new Set()
 ongoing=ongoing.filter(([c])=>!seen.has(c.ID)&&seen.add(c.ID))
 const items=channels.filter(c=>!c.Single)
 const count=k=>pairs.filter(([,v])=>v.Status===k).length
 const recent=pairs.filter(([,v])=>v.Status==='Downloaded'&&v.Finished).sort((a,b)=>b[1].Finished-a[1].Finished)
 const dated=k=>pairs.filter(([,v])=>v[k]>=today&&v.Status==='Available'&&(k!=='Expires'||v[k]<=end)).sort((a,b)=>a[1][k].localeCompare(b[1][k]))
 const list=(title,data,k,act)=>group(title,(data.slice(0,5).map(([c,v])=>'<div class="spread"><button class="videoTitle" data-act="open" data-c="'+esc(c.ID)+'">'+esc(c.Title)+' · '+episodeLabel(v)+esc(v.Title)+'</button><small>'+esc(k?v[k]:displayTime(new Date(v.Finished*1000)))+'</small></div>').join('')||'<p class="muted">No entries</p>')+button(act,'View all'))
 const speed=pairs.reduce((n,[,v])=>n+(v.Hold?0:v.Transfer?.Speed||0),0)
 const cards=[['TV Shows',items.filter(c=>c.Kind==='TV Shows').length],['Movies',items.filter(c=>c.Kind==='Movies').length],['Creators',items.filter(c=>!c.Kind||c.Kind==='Creators').length],['Downloaded',count('Downloaded')],['Downloading',count('Downloading')],['Queued',count('Queued')],['Failed',count('Failed')],['Reported speed',speed?rateText(speed):'—']]
 const releases=pairs.filter(([,v])=>v.AirDate&&v.AirDate<=today).sort((a,b)=>b[1].AirDate.localeCompare(a[1].AirDate))
 const added=items.slice().sort((a,b)=>b.Added-a.Added).slice(0,6)
 const live=pairs.filter(([,v])=>active(v))
 main.innerHTML='<div class="bar"><h2>Home</h2>'+button('Queue','Open queue')+'</div><div class="body workspace">'+desk.home({
 'Library statistics':'<div class="stats">'+cards.map(([label,n])=>'<article><strong>'+n+'</strong><small>'+label+'</small></article>').join('')+'</div>',
 'Continue watching':'<h3>Continue watching</h3>'+(ongoing.length?'<div class="rail">'+ongoing.slice(0,12).map(([c,v])=>homeCard(c,v)).join('')+'</div>':'<p class="muted">Pause a video to resume here.</p>'),
 'Active downloads':!live.length?'':'<h3>Active downloads</h3><div data-total-rate>'+desk.total()+'</div>'+live.slice(0,5).map(([c,v])=>row(c,v)).join(''),
 'New releases':releases.length?list('New releases',releases,'AirDate','Calendar'):'',
 'Recently added':'<h3>Recently added</h3>'+(added.length?'<div class="rail">'+added.map(c=>homeCard(c)).join('')+'</div>':'<p class="muted">No titles added yet.</p>'),
 'Recently downloaded':list('Recently downloaded',recent,'','History'),
 'Upcoming releases':list('Upcoming releases',dated('AirDate').sort((a,b)=>a[1].AirDate.localeCompare(b[1].AirDate)),'AirDate','Calendar'),
 'Expiring soon':list('Expiring soon',dated('Expires'),'Expires','Expiring Soon'),
 'Storage and health':'<div id="capacity"></div>'
 },arrUI.greeting(items.length,'title',ongoing.length))+'</div>'
 capacity()
}
async function capacity(){
 const host=$('capacity')
 if(!host)return
 try{
 if(!overview||Date.now()-overviewTime>60000){overview=await sys('overview');overviewTime=Date.now()}
 if(!host.isConnected)return
 const disks=(overview.Disks||[]).filter(d=>d.Total)
 host.innerHTML=group('Storage and health',storageByLibrary()+disks.map(d=>line(d.Name,bytes(d.Free)+' free of '+bytes(d.Total))).join('')+(overview.Issues||[]).map(x=>'<p class="danger">'+esc(x)+'</p>').join('')+button('Status','System status'))
 }catch(e){host.textContent=e.message}
}
function libraryOptions(c,monitorOnly){
 const f=c.Filter||{}
 if(!monitorOnly)return ctl('Favorite','Favourite',c.Favorite,'checkbox')
 return '<details><summary>Automatic download filters</summary><p>Case-insensitive title patterns. Use | for alternatives. Limits skip unknown dates or durations. Manual downloads stay available.</p>'+ctl('Include','Include title pattern',f.Include)+ctl('Exclude','Exclude title pattern',f.Exclude)+ctl('Since','Published on or after',f.Since,'date')+ctl('MinMinutes','Minimum minutes',f.MinMinutes||0,'number')+ctl('MaxMinutes','Maximum minutes (0 unlimited)',f.MaxMinutes||0,'number')+'</details>'
}
function sourceOptions(k,r){
 return ctl('Cooldown','Minimum rate-limit cooldown in minutes (0 automatic)',r.Cooldown||0,'number')+ctl('Paused','Pause new downloads',r.Paused,'checkbox')+ctl('FromHour','Start hour (0–23)',r.FromHour||0,'number')+ctl('ToHour','End hour (same hour allows all day)',r.ToHour||0,'number')+ctl('Retries','Automatic retries (0–10)',r.Retries||0,'number')+ctl('RetryMinutes','Minutes between retries',r.RetryMinutes||1,'number')+(k==='SVT Play'?'':ctl('RateKiB','Limit per transfer in KiB/s (0 unlimited)',r.RateKiB||0,'number'))
}

let sharedRoots=new Set()
const pendingWatch=new Map()
function saveWatch(c,v,value,seed=false){
 if(!seed&&!sharedRoots.has(c.Base))return Promise.resolve()
 const k=positionKey(c,v)
 const Mark={Played:value==='done',MS:value==='done'?0:Math.round((Number(value)||0)*1000)}
 const job=(pendingWatch.get(k)||Promise.resolve()).catch(()=>{}).then(()=>api('playback-sync',{Op:'mark',File:{Show:c.ID,Item:v.ID,Revision:v.LocalRevision},Mark,Seed:seed}))
 pendingWatch.set(k,job)
 job.then(()=>{},e=>error(e)).finally(()=>{if(pendingWatch.get(k)===job)pendingWatch.delete(k)})
 return job
}
function syncLibraryPlayback(){return sync(true)}
function cacheWatch(c,v){
 if(!sharedRoots.has(c.Base)||!v.LocalRevision||v.WatchRevision!==v.LocalRevision)return
 const k=positionKey(c,v)
 if(pendingWatch.has(k))return
 if(v.WatchState.MS>0)localStorage.setItem(k,String(v.WatchState.MS/1000))
 else if(v.WatchState.Played)localStorage.setItem(k,'done')
 else localStorage.removeItem(k)
 localStorage.setItem(k+'.last',String(v.WatchChanged))
}
function positionKey(c,v){return 'playarr.position.'+JSON.stringify([c.ID,v.ID,v.LocalRevision])}
function playState(c,v){
 if(v.Status!=='Downloaded')return ''
 const pos=localStorage.getItem(positionKey(c,v))
 const meter=Number(pos)>0&&v.Duration>0?'<progress class="listenProgress" aria-label="Playback" max="'+Number(v.Duration)+'" value="'+Number(pos)+'"></progress>':''
 return pos==='done'?' · Watched':Number(pos)>0?meter+'Resume at '+Math.floor(pos/60)+':'+String(Math.floor(pos%60)).padStart(2,'0'):''
}
function playButton(v){
 return v.Status==='Downloaded'&&v.LocalPath&&v.LocalRevision?button('watch','▶ Play'):''
}
function watchLocal(c,v,restart=null){
 const pos=Number(localStorage.getItem(positionKey(c,v)))
 if(restart===null&&pos>0&&desk.askResume())return resumeChoice(v.Title,pos,start=>watchLocal(c,v,start))
 const previous=$('videoDock')
 if(previous)previous.querySelector('[data-close]').click()
 const box=document.createElement('section')
 box.id='videoDock'
 box.setAttribute('aria-label','Video player')
 box.innerHTML=`<div><strong></strong><button data-expand>Expand</button><button data-close aria-label="Close player">✕</button></div>
 <video controls playsinline></video><div><button data-step="-15">−15s</button><button data-step="30">+30s</button>
 <select aria-label="Playback speed">${[0.5,0.75,1,1.25,1.5,2].map(n=>'<option value="'+n+'">'+n+'×</option>').join('')}</select>
 <label><input type="checkbox" data-full> Auto fullscreen</label><button data-pip>Picture in picture</button></div><small role="status"></small>`
 document.body.append(box)
 const find=q=>box.querySelector(q),p=find('video'),msg=find('small')
 find('strong').title=find('strong').textContent=v.Title||c.Title
 const full=find('[data-full]')
 full.checked=localStorage.getItem('autoFullscreen')==='yes'
 full.onchange=()=>{localStorage.setItem('autoFullscreen',full.checked?'yes':'no');if(full.checked)p.requestFullscreen?.().catch(()=>{})}
 if(full.checked)p.requestFullscreen?.().catch(()=>{})
 dockVideo(box,p,find('strong'),'playarr.video.')
 const key=positionKey(c,v)
 desk.playing(c,v,p)
 const auto=document.createElement('label')
 auto.innerHTML='<input type="checkbox"> Auto next'
 const check=auto.firstChild
 check.checked=localStorage.getItem('playarr.autonext')==='yes'
 check.onchange=()=>localStorage.setItem('playarr.autonext',check.checked?'yes':'no')
 find('select').after(auto)
 p.volume=Math.min(1,Math.max(0,Number(localStorage.getItem('playarr.volume')??1)||0))
 p.onvolumechange=()=>localStorage.setItem('playarr.volume',p.volume)
 let saved=0
 p.ontimeupdate=()=>{if(Date.now()-saved>5000){save();saved=Date.now()}}
 function save(){
  if(!Number.isFinite(p.duration))return
  const done=p.ended||(p.duration>4&&p.currentTime>=p.duration-2)
  if(done||p.currentTime>0){
   localStorage.setItem(key,done?'done':String(p.currentTime))
   saveWatch(c,v,localStorage.getItem(key))
   localStorage.setItem(key+'.last',String(Date.now()))
  }
 }
 p.onloadedmetadata=()=>{if(Number.isFinite(p.duration))localStorage.setItem(key+'.length',String(p.duration));const t=Number(localStorage.getItem(key));if(!restart&&t>0&&t<p.duration)p.currentTime=t}
 p.onpause=p.onended=()=>{save();if(!document.querySelector('dialog[open]')&&['Home','Library'].includes(view))render()}
 p.addEventListener('ended',()=>{
  if(!check.checked||c.Kind==='Movies')return
  const show=channels.find(x=>x.ID===c.ID)
  const episodes=show?.Kind==="TV Shows"?[...show.Videos].sort((a,b)=>a.Season-b.Season||a.Episode-b.Episode):show?.Videos
  const index=episodes?.findIndex(x=>x.ID===v.ID)??-1
  if(index<0)return
  const next=episodes.slice(index+1).find(x=>x.Status==='Downloaded'&&x.LocalPath&&x.LocalRevision&&localStorage.getItem(positionKey(show,x))!=='done')
  if(next)desk.countdown(p,next.Title,()=>watchLocal(show,next))
 })
 window.addEventListener('pagehide',save)
 find('[data-close]').onclick=()=>{p.pause();save();window.removeEventListener('pagehide',save);p.removeAttribute('src');p.load();box.remove()}
 find('[data-expand]').onclick=e=>{e.currentTarget.textContent=box.classList.toggle('wide')?'Shrink':'Expand'}
 for(const b of box.querySelectorAll('[data-step]'))b.onclick=()=>{p.currentTime=Math.max(0,p.currentTime+Number(b.dataset.step))}
 const speed=find('select')
 speed.value=localStorage.getItem('playarr.speed')||'1'
 p.defaultPlaybackRate=p.playbackRate=Number(speed.value)||1
 speed.onchange=()=>{p.playbackRate=Number(speed.value);localStorage.setItem('playarr.speed',speed.value)}
 const pip=find('[data-pip]')
 pip.hidden=!document.pictureInPictureEnabled
 pip.onclick=async()=>{try{if(document.pictureInPictureElement)await document.exitPictureInPicture();else await p.requestPictureInPicture()}catch{msg.textContent='Picture in picture unavailable.'}}
 const original='api/play?'+new URLSearchParams({id:c.ID,video:v.ID})
 let retrying=false
 p.onerror=async()=>{
  if(!box.isConnected)return
  if(retrying){msg.textContent='This browser could not play the MP4 copy.';return}
  retrying=true
  const started=Date.now()
  msg.textContent='Preparing a browser-compatible MP4…'
  const url=original+'&compatible=1'
  try{
   while(box.isConnected){
    const res=await fetch(url,{method:'HEAD',headers:{'X-PlayArr':'1'},cache:'no-store'})
    if(!box.isConnected)return
    if(res.status===202){
     const seconds=Math.floor((Date.now()-started)/1000)
     msg.textContent='Preparing MP4 · '+seconds+'s elapsed · Playback will start automatically'
     await new Promise(resolve=>setTimeout(resolve,seconds<5?500:1500));continue
    }
    if(res.redirected||[401,403].includes(res.status)){msg.textContent='Sign in again to play this episode.';return}
    if(!res.ok||!res.headers.get('content-type')?.startsWith('video/mp4')){
     msg.textContent=({404:'File missing or changed. Refresh and scan this show.',409:'Another video is being prepared. Try again shortly.',503:'FFmpeg is unavailable. Check System tools.'})[res.status]||'MP4 conversion failed. Check FFmpeg and free disk space.'
     return
    }
    p.src=url
    p.play().catch(()=>{if(!p.error)msg.textContent='Press Play to start.'})
    return
   }
  }catch{msg.textContent='Could not reach PlayArr. Check your connection.'}
 }
 p.src=original
 p.play().catch(()=>{if(!p.error)msg.textContent='Press Play to start.'})
 p.onplaying=()=>{msg.textContent=''}
}
function videoDetails(c,v){
 if(!v)return
 const path=v.LocalPath?[c.Base,c.Folder,v.LocalPath].join('/'):''
 const facts=[['Status',displayStatus(v)],['Provider',service(v.URL?{Source:v.URL}:c)],['Season',v.SeasonName||v.Season],['Published',v.AirStamp?displayTime(new Date(v.AirStamp)):v.AirDate],['Expires',v.Expires],['Duration',v.Duration?Math.round(v.Duration/60)+' min':''],['Quality profile',c.Profile||'Provider default'],['Video ID',v.ID],['Resolution',v.Height?v.Height+'p':''],['Media',v.Technical],['Size',v.Bytes?bytes(v.Bytes):'']]
 modal.innerHTML='<div class="spread">'+(c.Single?'<b>'+esc(c.Title)+'</b>':'<button type="button" class="parentTitle" data-act="open" data-c="'+esc(c.ID)+'">'+esc(c.Title)+' <span aria-hidden="true">→</span></button>')+button('close','Close')+'</div><h2>'+episodeLabel(v)+esc(v.Title)+'</h2><section class="videoFacts">'+facts.filter(x=>x[1]).map(([k,val])=>'<div><small>'+k+'</small><br>'+esc(String(val))+'</div>').join('')+'</section><p>'+desk.rich(v.Summary||c.Overview||'')+'</p><a target="_blank" rel="noopener" href="'+esc(v.URL||'https://www.youtube.com/watch?v='+v.ID)+'">View on provider ↗</a>'+(path?'<section class="panel fileCard"><h3>File on disk</h3><code>'+esc(path)+'</code><p></p>'+(v.Status==='Downloaded'&&v.LocalRevision?'<button class="danger" id="removeVideo">Remove from disk…</button>':'')+'<p role="alert"></p></section>':'')
 desk.neighbors(c,v,modal.querySelector('.videoFacts'),item=>videoDetails(c,item))
 if(v.LocalRevision&&v.Status==='Downloaded'){
  const action=document.createElement('button')
  const k=positionKey(c,v),prev=localStorage.getItem(k)
  action.textContent=prev==='done'?'Mark unwatched':'Mark watched'
  action.onclick=()=>{
   if(prev==='done')localStorage.removeItem(k);else localStorage.setItem(k,'done')
   saveWatch(c,v,localStorage.getItem(k))
   modal.close();render()
   desk.undo(prev==='done'?'Marked unwatched':'Marked watched',()=>{if(prev===null)localStorage.removeItem(k);else localStorage.setItem(k,prev);saveWatch(c,v,prev);render()})
  }
  modal.querySelector('.videoFacts').after(action)
  if(v.RecycleAfter||prev==='done'&&v.Finished&&!c.Imported){
   const b=document.createElement('button')
   b.textContent=v.RecycleAfter?'Cancel recycling · '+new Date(v.RecycleAfter*1000).toLocaleDateString():'Schedule recycling'
   b.onclick=async()=>{
    try{
     let days=0
     if(!v.RecycleAfter){
      const keep=(await sys('get')).Pref.RecycleDays
      if(!keep){alert('Enable the recycle bin in Media Management first.');return}
      const answer=prompt('Days until this file moves to the recycle bin (1–365)','30')
      if(answer===null)return
      days=Number(answer)
      if(!Number.isInteger(days)||days<1||days>365){alert('Choose 1–365 days.');return}
      if(!await arrConfirm('Schedule recycling','Recycle '+path+' in '+days+' days for all users? The bin currently keeps files for '+keep+' days. This schedule stays active if you mark it unwatched.'))return
     }
     await sys('scheduleRecycle',{ID:c.ID,Name:v.ID,Revision:v.LocalRevision,Days:days})
     modal.close();await sync(true)
    }catch(e){alert(e.message)}
   }
   action.after(b)
  }
 }
 showDrawer()
 if(c.Kind==='TV Shows')mapEpisode(c,v)
 const remove=$('removeVideo')
 if(remove){const play=document.createElement('button');play.type='button';play.textContent='▶ Play';play.onclick=()=>{modal.close();watchLocal(c,v)};remove.before(play)}
 if(remove)remove.onclick=async()=>{
  const days=(await sys('get')).Pref.RecycleDays
  if(!await ask((days?'Recycle for '+days+' days · ':'Permanently remove ')+path+'? The library entry will remain and automatic downloads for this video will stop.'))return
  remove.disabled=true
  try{
   await sys('removeVideo',{ID:c.ID,Name:v.ID,File:v.LocalPath,Revision:v.LocalRevision})
   if(remove.isConnected)modal.close()
   await sync(true)
  }catch(e){remove.disabled=false;remove.nextElementSibling.textContent=e.message}
 }
}
function showDrawer(){
 modal.setAttribute('aria-label',modal.querySelector('h2')?.textContent||'Settings')
 if(!modal.open)modal.showModal()
 modal.scrollTop=0
 modal.querySelector('[autofocus]')?.focus({preventScroll:true})
}
function ask(message){return arrConfirm('Confirm change',message)}
function error(e){$('notice').dataset.kind='error';$('notice').style.color='';clearTimeout(timer);timer=null;$('notice').textContent=e.message;if(!/database|storage|permission|disk|read.only|in memory only|no space/i.test(e.message))timer=setTimeout(()=>$('notice').textContent='',7000)}
const metadataRequests=new Map()
async function api(action,data,signal){
 const id=action==='refresh'&&data?.Channel
 if(id){
  metadataRequests.set(id,(metadataRequests.get(id)||0)+1)
  paintMetadata(id)
 }
 try{return await requestAPI(action,data,signal)}
 finally{
  if(id){
   const left=metadataRequests.get(id)-1
   if(left)metadataRequests.set(id,left)
   else metadataRequests.delete(id)
   paintMetadata(id)
  }
 }
}
async function requestAPI(action,data,signal){
 const res=await fetch('api/'+action,data?{signal,method:'POST',headers:{'X-PlayArr':'1','Content-Type':'application/json'},body:JSON.stringify(data)}:{})
 if(res.status===401&&document.documentElement.dataset.accessMode==='protected')location.reload()
 if(!res.ok)throw Error(await res.text())
 return res.json()
}
function episodeLabel(v){
 return v.Season&&v.Episode?'S'+String(v.Season).padStart(2,'0')+'E'+String(v.Episode).padStart(2,'0')+' · ':''
}
function libraryKind(c){
 return isYouTubePlaylist(c)?'Playlists':c?.Kind||'Creators'
}
function channelTabs(c){
 if(isYouTubePlaylist(c))return ''
 if(c.Kind==='TV Shows'||c.Single||service(c)!=='YouTube')return ''
 return '<div class="actions" id="creatorTabs">'+(c.Avatar?'<img alt="" width="42" height="42" style="border-radius:50%" src="'+esc(c.Avatar)+'">':'')+(c.Subscribers?'<small>'+Number(c.Subscribers).toLocaleString()+' subscribers</small>':'')+['All','Videos','Shorts','Streams','Playlists'].map((t,i)=>'<button data-tab="'+(i?t.toLowerCase():'')+'">'+(t==='Streams'?'Past streams':t)+'</button>').join('')+'</div><p class="muted" id="tabHint">Shorts and past streams load on demand and stay out of automatic downloads.</p><div id="playlistLinks"></div>'
}
function mediaSearch(c){
 if(!c.Videos.length)return ''
 const label=c.Kind==='TV Shows'?'Search episodes by title, S01E02 or date':'Search videos by title or video ID'
 return channelTabs(c)+'<div class="mediaSearch"><input type="search" id="mediaQuery" data-owner="'+esc(c.ID)+'" aria-label="'+label+'" placeholder="'+(c.Kind==='TV Shows'?'Search episodes':'Search videos')+'" title="'+label+'"><output aria-live="polite" for="mediaQuery" class="muted"></output></div><div class="actions" id="videoFilters"><details id="episodeOptions"><summary>Filters</summary><div class="episodeOptions"><select aria-label="Download status">'+['All statuses','Available','Downloaded','Queued','Downloading','Failed','Streaming only'].map(x=>'<option>'+x+'</option>').join('')+'</select><select aria-label="Duration"><option>Any duration</option><option>Under 3 min</option><option>3–20 min</option><option>Over 20 min</option></select><select aria-label="Resolution"><option>Any resolution</option><option>720p+</option><option>1080p+</option><option>2160p+</option></select><label class="afterDate">Published since<input id="publishedAfter" type="date"></label></div></details><button id="clearEpisodeFilters" hidden>Clear</button><button id="pickAll">Select matches</button><button id="queuePicks" disabled>Download selected</button></div>'
}
function bindMediaSearch(c,prior,selection){
 const input=$('mediaQuery')
 if(!input)return
 const rows=[...main.querySelectorAll('.row[data-v]')]
 const groups=[...main.querySelectorAll('details[data-group]')]
 const filters=[...$('videoFilters').querySelectorAll('select')]
 const videos=new Map(c.Videos.map(v=>[v.ID,v]))
 const picks=new Map()
 const update=()=>{
  const visible=[...picks.values()].filter(x=>!x.closest('.row').hidden)
  const n=visible.filter(x=>x.checked).length
  $('pickAll').hidden=!visible.length
  $('pickAll').textContent=n&&n===visible.length?'Deselect all':'Select matches'
  $('queuePicks').hidden=!n
  $('queuePicks').disabled=!n
  $('queuePicks').textContent='Download selected ('+n+')'
 }
 for(const row of rows){
 const id=row.dataset.v
 if(!canQueue(c,videos.get(id)))continue
 const box=document.createElement('input')
 box.type='checkbox';box.setAttribute('aria-label','Select '+videos.get(id).Title);box.onchange=update
 row.prepend(box);picks.set(id,box)
 }
 $('pickAll').onclick=()=>{
 const boxes=[...picks.values()].filter(x=>!x.closest('.row').hidden)
 const on=boxes.some(x=>!x.checked)
 boxes.forEach(x=>x.checked=on);update()
 }
 $('queuePicks').onclick=async()=>{
 const IDs=[...picks].filter(([,x])=>x.checked&&!x.closest('.row').hidden).map(([id])=>id)
 if(!await ask('Queue '+IDs.length+' selected downloads?'))return
 try{await command({Op:'bulk',Channel:c.ID,IDs});await sync(true);notifySuccess('Queued '+IDs.length+' downloads')}catch(e){error(e)}
 }
 filters.forEach(x=>x.onchange=filter)
 let tab=''
 const date=$('publishedAfter')
 date.onchange=filter
 if($('creatorTabs'))$('creatorTabs').onclick=async e=>{
 const target=e.target.dataset.tab
 if(target===undefined)return
 tab=target;filter()
 if(!target||target==='videos')return
 const hint=$('tabHint')
 hint.textContent='Refreshing '+target+'…'
 try{await sys('creatorTab',{ID:c.ID,Name:target});await sync(true)}catch(err){if(hint.isConnected)hint.textContent=err.message;else error(err)}
 }
 const options=$('episodeOptions')
 input.snapshot=()=>({expanded:options.open,tab,date:date.value,filters:filters.map(x=>x.selectedIndex),ids:[...picks].filter(([,x])=>x.checked).map(([id])=>id)})
 const index=new Map(c.Videos.map(v=>[v.ID,[episodeLabel(v),v.Title,v.ID,v.AirDate,v.SeasonName,v.Summary].join(' ').toLowerCase()]))
 function filter(){
  const link=input.value.match(/(?:youtu[.]be\/|[?&]v=|shorts\/)([a-zA-Z0-9_-]{11})/)
 const terms=(link?link[1]:input.value).toLowerCase().split(/\s+/).filter(Boolean)
  if($('creatorTabs')){
 for(const b of $('creatorTabs').querySelectorAll('button'))b.classList.toggle('primary',b.dataset.tab===tab)
 $('playlistLinks').innerHTML=tab==='playlists'?((c.Playlists||[]).map(x=>'<p><a target="_blank" rel="noopener" href="https://www.youtube.com/playlist?list='+encodeURIComponent(x.ID)+'">'+esc(x.Title)+' ↗</a> <button data-act="playlistAdd" data-list="'+esc(x.ID)+'">Add playlist</button></p>').join('')||'No playlists listed'):''
 }
 $('videoFilters').hidden=tab==='playlists'
 input.parentNode.hidden=tab==='playlists'
 const filterCount=filters.filter(x=>x.selectedIndex).length+Number(!!date.value)
 options.querySelector('summary').textContent=filterCount?'Filters ('+filterCount+')':'Filters'
 $('clearEpisodeFilters').hidden=!(filterCount||input.value)
 let count=0
 for(const row of rows){
   const v=videos.get(row.dataset.v),d=v.Duration
   row.hidden=(tab&&tab!==(v.Tab||'videos'))||(date.value&&(!v.AirDate||v.AirDate<date.value))||(filters[2].selectedIndex&&!(v.Height>=parseInt(filters[2].value)))||(filters[0].selectedIndex>0&&filters[0].value!==v.Status)||![true,d>0&&d<180,d>=180&&d<=1200,d>1200][filters[1].selectedIndex]||!terms.every(term=>index.get(row.dataset.v).includes(term))
   if(!row.hidden)count++
  }
  for(const group of groups){
   group.hidden=!group.querySelector('.row:not([hidden])')
   if(terms.length||filterCount){
    group.dataset.beforeSearch??=String(group.open)
    group.open=!group.hidden
   }else if(group.dataset.beforeSearch){
    group.open=group.dataset.beforeSearch==='true'
    delete group.dataset.beforeSearch
   }
  }
  update()
  input.nextElementSibling.textContent=count?count+' of '+rows.length:'No matches'
 }
 $('clearEpisodeFilters').onclick=()=>{
  filters.forEach(x=>x.selectedIndex=0)
  date.value=input.value=''
  options.open=false
  filter()
  input.focus()
 }
 input.oninput=filter
 if(prior?.dataset.owner===c.ID){
  input.value=prior.value
  const snapshot=prior.snapshot();options.open=snapshot.expanded;tab=snapshot.tab;date.value=snapshot.date
  filters.forEach((x,i)=>x.selectedIndex=snapshot.filters[i])
  for(const id of snapshot.ids)if(picks.has(id))picks.get(id).checked=true
  if(selection){input.focus({preventScroll:true});input.setSelectionRange(...selection)}
 }
 filter()
}
function canQueue(c,v){
 return ['Available','Failed'].includes(v.Status)&&!disabledSources[service(v.URL?{Source:v.URL}:c)]
}
function seasonButton(c,n,list){
 const count=list.filter(v=>canQueue(c,v)).length
 const name=typeof n==='string'?n:n?'Season '+n:'Unassigned episodes'
 return '<button type="button" class="seasonDownload" data-act="seasonQueue" data-label="'+esc(name)+'" '+(count?'':'disabled')+'>'+(n?'↓ Download season':'↓ Download all')+' ('+count+')</button>'
}
function episodeList(c,videos){
 if(c.Kind==='Movies')return '<h3>Files</h3><div class="activityTable"><table><thead><tr><th>Relative path</th><th>Video and audio</th><th>Size</th><th>Quality</th><th>Source</th><th>Status</th><th></th></tr></thead><tbody>'+videos.map(v=>'<tr data-c="'+esc(c.ID)+'" data-v="'+esc(v.ID)+'"><td style="overflow-wrap:anywhere"><button class="videoTitle" data-act="videoDetails">'+esc(v.LocalPath||v.Title)+'</button></td><td>'+esc(v.Technical||'—')+'</td><td>'+(v.Bytes?bytes(v.Bytes):'—')+'</td><td>'+(v.Height?v.Height+'p':'—')+'</td><td>'+service(c)+'</td><td>'+esc(displayStatus(v))+playState(c,v)+(v.Status==='Downloading'?' '+Math.floor(v.Progress||0)+'%':'')+'</td><td>'+playButton(v)+(['Available','Failed'].includes(v.Status)?button('queue',v.Status==='Failed'?'Retry':'↓ Download'):v.Status==='Queued'&&view!=='Queue'?button('cancel','Cancel'):'')+'</td></tr>').join('')+'</tbody></table></div>'
 if(c.Kind!=='TV Shows')return showFacts(c,false)+(c.Overview?'<p>'+desk.rich(c.Overview)+'</p>':'')+'<h3>Uploads</h3>'+mediaSearch(c)+videos.map(v=>row(c,v)).join('')

 const groups=new Map()
 for(const v of videos){
  const n=seasonKey(v)
  if(!groups.has(n))groups.set(n,[])
  groups.get(n).push(v)
 }
 let out=c.Overview?'<p>'+desk.rich(c.Overview)+'</p>':''
 out+=showFacts(c,false)+mediaSearch(c)
 if(!c.Videos.length)out+='<p class="muted">No episodes available yet. '+(c.Monitor?'Monitoring for new episodes.':'Enable monitoring to queue future episodes.')+'</p>'
 if(groups.size>1)out+='<div class="actions">'+button('expand','Expand all')+button('collapse','Collapse all')+'</div>'
 if(c.Guide)out+='<p><a target="_blank" rel="noopener" href="https://www.tvmaze.com/shows/'+Number(c.Guide)+'">Episode guide from TVmaze</a></p>'
 for(const n of [...groups.keys()].sort((a,b)=>String(b).localeCompare(String(a),'sv',{numeric:true}))){
  const list=groups.get(n)
  if(n&&!desk.sorting(c.ID))list.sort((a,b)=>b.Episode-a.Episode||(b.AirDate||'').localeCompare(a.AirDate||''))
  const key=c.ID+'-'+n
  const watched=list.filter(v=>localStorage.getItem(positionKey(c,v))==='done').length
  const prior=Array.from(main.querySelectorAll('details[data-group]')).find(el=>el.dataset.group===key)
  const closed=prior?.dataset.beforeSearch?prior.dataset.beforeSearch==='false':prior?!prior.open:watched===list.length||out.includes('data-group=')
  out+='<details class="panel" data-group="'+esc(key)+'" '+(closed?'':'open')+'><summary>'+(c.Details?.SeasonArt?.[n]?'<img width="42" loading="lazy" alt="" src="'+esc(c.Details.SeasonArt[n])+'"> ':'')+(typeof n==='string'?esc(n):n?'Season '+n+(list[0].SeasonName?' · '+esc(list[0].SeasonName):''):c.Kind==='TV Shows'?'Unassigned episodes':'Videos')+'<span class="hubSeason">'+watched+' / '+list.length+' watched</span>'+downloadMeter({Videos:list})+seasonButton(c,n,list)+'</summary>'+list.map(v=>row(c,v)).join('')+'</details>'
 }
 return out||'<p>No matching videos.</p>'
}
async function importPage(kind='TV Shows',path=''){
 if(kind==='Creators')kind='Content Creators'
 const host=importPanel(kind,path)
 let roots
 try{roots=await api('roots',{Kind:kind,Root:path})}catch(e){host.textContent=e.message;return}
 if(!host.isConnected)return
 host.innerHTML='<div class="importTools"><input type="search" id="importFilter" placeholder="Filter by title or local path…" aria-label="Filter by title or local path"></div><p class="muted">Review matches before importing. New downloads go into the folder shown for each title. Existing files stay in place. Only future releases are monitored.</p><div id="candidates"></div>'
 const filter=$('importFilter'),selectedRoot=roots[0]
 if(selectedRoot)host.closest('dialog').querySelector('code').textContent=selectedRoot.Path
 if(!roots.length){host.textContent='Configure media folders in Settings to begin.';return}
 draw()
 function draw(){
  host.stopPreviews?.()
  const r=selectedRoot,box=$('candidates')
  kind=r.Kind
  filter.oninput=null
  filter.disabled=!!r.Problem||!r.Folders?.length
  box.replaceChildren()
  if(r.Problem||!r.Folders?.length){box.textContent=r.Problem||'No unassigned folders in this root.';return}
  const providers=(r.Kind==='Content Creators'?['YouTube']:['SVT Play','TV4 Play',...(r.Kind==='TV Shows'?['NRK TV']:[])]).filter(k=>!disabledSources[k]&&!sourceRules[k]?.NoSearch)
  if(!providers.length){box.textContent='Enable interactive search in Settings → Services.';return}
  const cooldown=new Map()
  const normalize=t=>t.toLowerCase().normalize('NFD').replace(/\p{M}/gu,'').replace(/[^\p{L}\p{N}]+/gu,' ').trim()
  const rows=[]
  box.innerHTML='<div class="spread"><button id="findAll">Search folders</button><small id="scanProgress" role="status"></small><button class="primary" id="applyImports" disabled>Import selected</button></div>'
  const apply=$('applyImports'),all=$('findAll')
  all.parentElement.insertAdjacentHTML('afterend','<div id="metadataState" role="status"></div><label id="matchFilter"><input type="checkbox">Show all folders <span class="muted"></span></label><p class="muted" id="emptyMatches"></p>')
  const showAll=$('matchFilter').querySelector('input'),summary=$('matchFilter').querySelector('span'),empty=$('emptyMatches')
  showAll.checked=r.Kind==='Content Creators'
  showAll.onchange=()=>{for(const row of rows)row.update();count()}
  let terms=[]
  filter.oninput=()=>{
   terms=normalize(filter.value).split(' ').filter(Boolean)
   showAll.onchange()
  }
  const jobs=[]
  const state=$('metadataState')
  let active=0,paused=false,finished=0,errors=0
  function pump(){
   while(!paused&&active<2&&jobs.length){
    const job=jobs.shift()
    if(!job.el.isConnected||job.el.previewJob!==job)continue
    active++
    job.load().finally(()=>{active--;if(job.el.previewJob===job)finished++;pump();count()})
   }
  }
  host.stopPreviews=()=>{jobs.length=0}
  function remaining(){return jobs.length+active}
  function count(){
   const matched=rows.filter(x=>x.result.length&&x.result.isConnected).length
   const failed=rows.filter(x=>x.failed).length
   if(!running&&!paused){all.disabled=false;all.textContent=remaining()?'Pause metadata':r.Kind==='Content Creators'&&!finished?'Search folders':'Search unselected'}
   state.setAttribute('aria-busy',String(!!(active||running)))
   const prefix=paused?'Paused':running?'Searching catalogues':remaining()?'Loading metadata':finished?'Metadata complete':''
   state.textContent=[prefix,finished||remaining()?finished+' finished':'',active?active+' loading':'',jobs.length?jobs.length+' waiting':'',errors?errors+' failed':''].filter(Boolean).join(' · ')
   const visible=rows.filter(x=>!x.el.hidden).length
   summary.textContent=(terms.length?'· '+visible+' shown ':'')+'· '+matched+' with results'+(failed?' · '+failed+' incomplete searches':'')
   empty.textContent=terms.length&&!visible?'No folders match this filter.':matched||showAll.checked?'':running?'Looking for matches…':'No results to display. Show all folders to edit titles or retry.'
   const n=rows.filter(x=>!x.el.hidden&&x.check.checked).length
   apply.textContent='Import selected ('+n+')';apply.disabled=!n
  }
  for(const name of r.Folders){
   const el=document.createElement('section')
   el.className='panel matchRow'
   el.innerHTML='<div class="spread"><b>'+esc(name)+'</b><small role="status" data-wait>Waiting for search</small></div><div class="matchInfo" hidden></div><details open><summary>Edit search</summary><div class="matchControls"><input aria-label="Search title"><button>Find</button></div></details><div class="matchControls" hidden><label class="importMark"><input type="checkbox" disabled aria-label="Select '+esc(name)+' for import"></label><select aria-label="Match"></select><button type="button" disabled>Import this folder</button></div>'
   const path=document.createElement('div')
   path.className='localPath'
   path.textContent=r.Path.replace(/\/+$/,'')+'/'+name
   el.querySelector('.spread').after(path)
   box.append(el)
   const result=el.querySelector('select'),[query,check]=el.querySelectorAll('input'),[find,one]=el.querySelectorAll('button'),status=el.querySelector('small')

   query.value=name.replace(/(?:[.]\d{4})?[.]tt\d+$/i,'').replace(/\s*\{(?:imdb|tmdb|tvdb)-[^}]+\}$/i,'').replace(/\s*\(\d{4}\)$/,'').replace(/[._]/g,' ').trim()
   const folderTitle=query.value
   const info=el.querySelector('.matchInfo'),edit=el.querySelector('details')
   const local=normalize(path.textContent)
   const row={check,el,find,result,metadata:'',update(){
    el.hidden=(!showAll.checked&&!result.length)||!terms.every(term=>local.includes(term)||row.metadata.includes(term))
   }}
   row.update()
   one.onclick=()=>importRows([row])
   function previewMatch(unique=false){
    const url=result.value,hit=result.selectedOptions[0]
    if(!hit)return
    check.checked=false;check.disabled=one.disabled=true;info.hidden=false
    const year=name.match(/[.](\d{4})[.]tt\d+$/)?.[1]||name.match(/\((\d{4})\)(?:\s*\{[^}]+\})?$/)?.[1]
    const fallback=hit.dataset.title
    row.metadata=normalize(fallback);row.update()
    status.setAttribute('data-wait','')
    status.setAttribute('aria-busy','false')
    status.textContent='Waiting for metadata · '+hit.dataset.service
    info.innerHTML='<div><h3>'+esc(fallback)+'</h3></div>'
    const job=el.previewJob={el,url,result,async load(){
     try{
      status.removeAttribute('data-wait')
      status.setAttribute('aria-busy','true')
      status.textContent='Loading metadata · '+hit.dataset.service
      const c=await api('preview',{URL:url,Kind:r.Kind,Folder:name})
      if(!el.isConnected||el.previewJob!==job||!result.isConnected)return
      row.metadata=normalize([fallback,c.Title,c.Details?.Name].join(' '));row.update()
      const d=c.Details,v=c.Videos||[],available=v.filter(x=>x.Status==='Available').length
      const covers=[...new Set([d?.Image?.Medium,c.Art,...Object.values(d?.SeasonArt||{}),v.find(x=>x.Thumb)?.Thumb].filter(Boolean))]
      row.empty=!available;const play=r.Kind!=='Content Creators'
      const conflict=year&&d?.Premiered&&d.Premiered.slice(0,4)!==year
      const exact=normalize(c.Title)===normalize(folderTitle)
      check.disabled=one.disabled=play&&(c.Kind!==r.Kind||(!available&&r.Kind!=='TV Shows'))
      const matched=unique&&exact&&!conflict&&!check.disabled
      status.textContent=(play&&c.Kind!==r.Kind?'Different media type':play&&!available?'No episodes available now':conflict?'Check year':matched?'Matched':'Review match')+' · '+hit.dataset.service
      count()
      const facts=[d?.Premiered?'Premiered '+d.Premiered:year?'Folder year '+year:'',v.length?available+' of '+v.length+(r.Kind==='TV Shows'?' episodes available':' videos available'):'']
      const text=c.Overview||v.find(x=>x.Summary)?.Summary
      info.innerHTML='<div><h3>'+esc(c.Title||fallback)+'</h3>'+showFacts(c)+'<p>'+esc(facts.filter(Boolean).join(' · '))+'</p>'+(text?'<details open><summary>'+(c.Overview?'Synopsis':'Episode summary')+'</summary><p>'+esc(text)+'</p></details>':'')+'</div>'
      if(covers.length){
       const img=new Image()
       img.alt='';img.referrerPolicy='no-referrer';img.onerror=()=>{if(covers.length)img.src=covers.shift();else img.remove()};img.src=covers.shift();info.prepend(img)
      }
     }catch(e){
      if(el.previewJob!==job)return
      errors++
      check.checked=false;check.disabled=one.disabled=true;status.textContent=e.message?.includes('temporarily paused')?'Provider cooling down · Retry later':'Could not verify · Retry';count()
      info.innerHTML='<div><h3>'+esc(fallback)+'</h3><span class="muted">Details unavailable</span></div>'
     }finally{if(el.previewJob===job)status.setAttribute('aria-busy','false')}
    }}
    jobs.push(job);pump();count()
   }
   rows.push(row)
   check.onchange=count
   function reset(){row.metadata="";el.previewJob=null;row.failed=false;info.hidden=true;check.checked=false;check.disabled=one.disabled=true;result.replaceChildren();result.parentElement.hidden=true;status.setAttribute('aria-busy','false');status.setAttribute('data-wait','');status.textContent='Waiting for search';count()}
   query.oninput=()=>{reset();showAll.checked=true;showAll.onchange()}
   result.onchange=()=>{check.checked=false;status.textContent='Selected · '+result.selectedOptions[0].dataset.service;previewMatch();count()}
   find.onclick=()=>row.search(false)
   row.search=async automatic=>{
    reset()
    const title=query.value.trim(),key=normalize(title)
    if(!key||title.length<2||title.length>150){status.textContent='Edit search title';edit.open=true;row.update();return}
    find.disabled=query.disabled=true
    status.removeAttribute('data-wait');status.setAttribute('aria-busy','true');status.textContent='Searching catalogues…'
    try{
     const responses=await Promise.allSettled(providers.map(async service=>{
      if(automatic&&cooldown.get(service)>Date.now())throw Error('Unavailable')
      try{return await api('search',{Service:service,URL:title,Kind:r.Kind})}
      catch(e){cooldown.set(service,Date.now()+30000);throw e}
     }))
     if(!el.isConnected)return
     const failed=[],hits=new Map()
     responses.forEach((reply,i)=>{
      if(reply.status==='rejected'){failed.push(providers[i]);return}
      for(const h of reply.value||[])hits.set(h.URL,{...h,service:providers[i],exact:normalize(h.Title)===key})
     })
     const sorted=[...hits.values()].filter(h=>r.Kind==='Content Creators'||h.exact||!automatic).sort((a,b)=>Number(b.exact)-Number(a.exact))
     for(const h of sorted){
      const opt=new Option(h.Title+' · '+h.service+(sorted.length>1?' · '+h.URL:''),h.URL)
      opt.dataset.title=h.exact?title:h.Title;opt.dataset.service=h.service;result.add(opt)
     }
     row.failed=!!failed.length
     edit.open=!result.length
     result.parentElement.hidden=!result.length
     status.textContent=failed.length?failed.join(' and ')+' unavailable · Retry':result.length?'Checking details…':'No matches'
     row.update();if(result.length)previewMatch(!failed.length&&sorted[0].exact&&!sorted[1]?.exact)
     count()
    }finally{if(!el.previewJob)status.setAttribute('aria-busy','false');find.disabled=query.disabled=false;row.update();count()}
   }
   row.save=async()=>{
    const url=result.value
    if(!url||check.disabled)return
    el.inert=true
    status.textContent='Importing…'
    try{
     const id=await api('import',{URL:url,Folder:name,Root:r.Path,Kind:r.Kind})
     check.checked=false
     r.Folders=r.Folders.filter(x=>x!==name)

     el.innerHTML='<div class="spread"><b>'+esc(name)+'</b><button data-act="open" data-c="'+esc(id)+'">Open in library</button></div>'
     el.querySelector('button').onclick=()=>host.closest('dialog').close()
     el.append(path);if(r.Kind==='TV Shows'&&row.empty)el.append('Future episodes will be queued automatically.')
    }catch(e){status.textContent=e.message}
    finally{el.inert=false}
   }
  }
  let running=false,pending=[]
  const progress=$('scanProgress')
  all.onclick=async()=>{
   if(!running&&!paused&&remaining()){paused=true;all.textContent='Resume';count();return}
   if(paused&&!pending.length){paused=false;pump();count();return}
   if(running){paused=true;running=false;all.disabled=true;count();return}
   paused=false;running=true;pump();count()
   all.textContent='Pause'
   const queue=pending.length?pending:rows.filter(x=>x.find.isConnected&&!x.check.checked&&!x.find.disabled)
   let done=0
   for(const x of queue){
    if(!running||!all.isConnected)break
    if(!x.check.checked&&!x.find.disabled&&x.find.isConnected)await x.search(true)
    progress.textContent=++done+' / '+queue.length+' checked'
   }
   pending=queue.slice(done)
   all.textContent=paused?'Resume':'Search unselected'
   running=false;count()
   all.disabled=false
  }
  count()
  if(r.Kind!=='Content Creators')all.click()
  apply.onclick=()=>importRows(rows.filter(x=>!x.el.hidden&&x.check.checked))
  async function importRows(selected){
   if(box.inert||!selected.length)return
   box.inert=filter.disabled=true
   try{for(const x of selected)await x.save();await sync(true)}catch(e){error(e)}
   finally{box.inert=filter.disabled=false;count()}
  }
 }
}

let changingQueue=false
async function queueAction(pause){
 if(changingQueue)return
 changingQueue=true
 const jobs=channels.flatMap(c=>c.Videos.filter(v=>active(v)&&!!v.Hold!==pause).map(v=>({Channel:c.ID,Video:v.ID})))
 let failures=0
 try{
 for(const job of jobs){
 try{await command({...job,Op:pause?'hold':'resume'})}catch{failures++}
 }
 await sync(true)
 if(failures)error({message:failures+' jobs could not change state. Jobs that are finishing cannot be paused.'})
 else notifySuccess((pause?'Paused ':'Resumed ')+jobs.length+' jobs')
 }finally{changingQueue=false}
}
function queueSummary(name,jobs){
 const running=jobs.filter(([,v])=>v.Status==='Downloading').length
 const speed=jobs.reduce((sum,[,v])=>sum+(v.Hold?0:v.Transfer?.Speed||0),0)
 const limit=name==='YouTube'&&(sourceRules[name]?.YouTubeDelay??120)>0?1:sourceRules[name]?.Parallel||1
 return [running+' downloading',(jobs.length-running)+' queued',speed?rateText(speed):'',
  disabledSources[name]||sourceRules[name]?.Paused?'Paused':'Limit '+limit].filter(Boolean).join(' · ')
}
function downloadQueues(list){
 return serviceNames.map(name=>{
  const jobs=list.filter(([c,v])=>service(v.URL?{Source:v.URL}:c)===name)
  if(!jobs.length)return ''
 
  jobs.sort(([,a],[,b])=>Number(b.Status==='Downloading')-Number(a.Status==='Downloading')||(b.Rank||0)-(a.Rank||0))
  return '<section class="panel downloadQueue"><div class="spread"><h2>'+esc(name)+'</h2><small data-queue-source="'+esc(name)+'">'+queueSummary(name,jobs)+'</small></div>'+jobs.map(([c,v])=>row(c,v)).join('')+'</section>'
 }).join('')
}
function rowSize(v){
 if(!active(v))return v.Bytes?bytes(v.Bytes):''
 const size=v.Transfer
 if(v.Status!=='Downloading'||!size)return ''
 const format=n=>n<1024?n+' B':n<2**20?(n/1024).toFixed(1)+' KiB':bytes(n)
 const received=format(size.Received)
 if(!size.Stream)return received+' written'
 if(!size.Total)return received+' downloaded'
 return 'Stream '+received+' of '+(size.Estimated?'≈ ':'')+format(size.Total)
}
function errorAdvice(v){
 const text=v.Error||''
 if(/storage|space|disk full/i.test(text))return 'Check free space in the media and temporary folders.'
 if(/permission|denied/i.test(text))return 'Check access to the destination folder.'
 if(/timeout|network|timed out/i.test(text))return 'Check the connection and retry.'
 if(/expired|unavailable|404/i.test(text))return 'Refresh the title to check availability.'
 return 'Check the provider and system logs before retrying.'
}
function expiryHint(date){
 const days=Math.ceil((Date.parse(date)-Date.now())/86400000)
 return days===0?'Expires today':days>0&&days<=14?'Expires in '+days+(days===1?' day':' days'):'Expires '+esc(date)
}
function row(c,v){
 const action=playButton(v)+queueButtons(v)+(v.Status==='Queued'&&view!=='Queue'?button('cancel','Cancel'):v.Status==='Failed'?button('queue','Retry'):v.Status==='Available'?button('queue','↓ Download'):'')
 const duration=v.Duration?Math.floor(v.Duration/60)+':'+String(Math.floor(v.Duration%60)).padStart(2,'0'):''
 return '<div class="row" data-c="'+c.ID+'" data-v="'+v.ID+'">'+desk.rowArt(c,v,(v.Thumb?'<img loading="lazy" alt="" src="'+esc(v.Thumb)+'">':v.URL?'<div class="provider">'+service({Source:v.URL})+'</div>':'<img loading="lazy" alt="" src="'+image(v)+'">'))+'<div class="grow"><button class="videoTitle" data-act="videoDetails">'+episodeLabel(v)+esc(v.Title)+'</button><br><small>'+[channel===c.ID?'':esc(c.Title),v.URL&&v.Thumb&&view!=='Queue'?service({Source:v.URL}):'',v.AirDate?'<span class="airDate">Aired '+esc(v.AirDate)+'</span>':'',desk.tags([duration,v.Height?v.Height+'p':'',v.Technical,rowSize(v)]),esc(queueInfo(v)),v.Upgrade>v.Height?v.Upgrade+'p upgrade available':'',v.Expires?expiryHint(v.Expires):''].filter(Boolean).join(' · ')+'</small>'+(v.Summary&&view!=='Queue'?'<p class="muted rowSummary">'+desk.rich(v.Summary)+'</p>':'')+(view!=='Queue'&&v.Error?desk.tech(v,c):'')+(v.Error?'<p class="danger">'+esc(v.Error)+'</p><small>'+errorAdvice(v)+'</small>':'')+'</div><div class="state '+(v.Hold?'Paused':v.Status)+'">'+(v.Hold?'Paused':v.Status==='Downloading'?(v.Progress>0?Math.floor(v.Progress)+'%<progress aria-label="Download progress" max="100" value="'+v.Progress+'"></progress>':'Downloading<progress aria-label="Downloading"></progress>'):displayStatus(v))+'<span class="playState">'+playState(c,v)+'</span></div>'+(view==='Queue'?'<div class="jobControls">'+action+'</div>':action)+'</div>'
}
const configPages=['Profiles','General','Downloads','Providers','Metadata','Tags','UI']
const systemPages=['Status','Recycle Bin','Tasks','Backups','Updates','Events','Logs']
const mediaPages=['Home','Calendar','Statistics','Wanted','Expiring Soon','History']
const sys=(Action,extra={})=>api('system',{Action,...extra})
const options=(list,value)=>list.map(x=>'<option '+(x===value?'selected':'')+'>'+esc(x)+'</option>').join('')
const ctl=(name,title,value,type='text')=>'<label>'+esc(title)+(Array.isArray(type)?'<select name="'+name+'">'+options(type,value)+'</select>':'<input name="'+name+'" type="'+type+'" '+(type==='checkbox'?(value?'checked':''):'value="'+esc(value??'')+'"')+'>')+'</label>'
const group=(title,body)=>'<h3>'+esc(title)+'</h3><section class="panel controls">'+body+'</section>'
const line=(label,content)=>'<div class="location"><b>'+esc(label)+'</b><span>'+content+'</span></div>'
const bytes=n=>n>=2**40?(n/2**40).toFixed(1)+' TiB':n>=2**30?(n/2**30).toFixed(1)+' GiB':(n/2**20).toFixed(1)+' MiB'
let expiryDays=Number('__EXPIRY__')||30
let [dateFormat,twelveHour,relativeDates]=typeof __DISPLAY_PREFS__==='undefined'?[]:__DISPLAY_PREFS__
let advanced=localStorage.getItem('advanced')==='true',zone='__ZONE__',warnings=0
function syncSidebar(){
 const slim=localStorage.getItem('playarr.slim')==='yes'
 document.body.classList.toggle('slim',slim)
 const fold=$('fold')
 fold.setAttribute('aria-expanded',String(!slim))
 fold.title=slim?'Expand sidebar':'Collapse sidebar'
 fold.setAttribute('aria-label',fold.title)
 fold.innerHTML=`<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${slim?'M9 5l7 7-7 7':'M15 5l-7 7 7 7'}"/></svg>`
}
const menuToggle=$('navToggle')
const narrowHeader=matchMedia('(max-width:360px)')
function searchHint(){$('search').placeholder=narrowHeader.matches?'Search':'Search library'}
narrowHeader.addEventListener('change',searchHint)
searchHint()
function showNavigation(open){
 document.body.classList.toggle('navOpen',open)
 menuToggle.setAttribute('aria-expanded',String(open))
}
menuToggle.onclick=()=>{
 const open=!document.body.classList.contains('navOpen')
 showNavigation(open)
 if(open){
  const current=$('nav').querySelector('.active')||$('nav').querySelector('[data-act]')
  current?.focus({preventScroll:true})
  current?.scrollIntoView({block:'nearest'})
 }
}
document.addEventListener('click',e=>{
 if(document.body.classList.contains('navOpen')&&!e.target.closest('#navToggle')&&(!e.target.closest('#nav')||e.target.closest('#nav [data-act]')))showNavigation(false)
},true)
document.addEventListener('keydown',e=>{
 if(e.key==='Escape'&&document.body.classList.contains('navOpen')){
  showNavigation(false)
  menuToggle.focus()
 }
})
document.addEventListener('focusin',e=>{
 if(document.body.classList.contains('navOpen')&&!e.target.closest('#nav,#navToggle'))showNavigation(false)
})
matchMedia('(max-width:760px)').addEventListener('change',()=>showNavigation(false))
function navigation(pairs){
 $('search').hidden=view==='Settings'
 const subIcons={Playlists:'M3 5h17M3 10h17M3 15h8M15 14l6 4-6 4z','TV Shows':'M2 5h20v13H2zM8 21h8',Movies:'M3 4h18v16H3zM3 10h18M7 4l3 6M14 4l3 6',Creators:'M8 5l11 7-11 7z'}
 const icons={Discover:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M16 8l-2.5 5.5L8 16l2.5-5.5Z',Home:'M2 11L12 3L22 11M5 10V21H19V10M10 21V14H14V21',Library:'M3 4v16M8 4v16M13 4l7 16',Calendar:'M3 6h18v15H3zM3 10h18M8 3v5M16 3v5',Statistics:'M3 3v18h18M8 16v-5M13 16V5M18 16V9',Wanted:'M12 3L2 21h20zM12 10v4M12 17v.3',Queue:'M12 3v12M7 10l5 5 5-5M3 15v6h18v-6',History:'M3 10a9 9 0 1 1 1 7M3 4v6h6M12 7v6l4 2',Settings:'M4 7h8m4 0h4M4 17h3m4 0h9M12 5h4v4h-4zM7 15h4v4H7z',logout:'M10 4H4v16h6M9 12h12m-5-5 5 5-5 5'}
 for(const [key,,,path] of settingCards)icons[key]=path
 const link=(key,title=key,count=0,selected=view===key)=>button(key,(icons[key]?sidebarIcon(icons[key]):'')+title+(count?' <b>'+count+'</b>':''),selected?'active':'')
 const settings=['Settings','settings','links','Transcoding','access'].includes(view)||configPages.includes(view)
 const system=systemPages.includes(view),library=['Library','Add'].includes(view)
 $('nav').innerHTML='<button id="fold"></button><small>Media</small>'+link('Home')+link('Discover')+link('Library','Library',0,library&&category==='All')+
 (library?['TV Shows','Movies','Creators','Playlists'].map(k=>'<button class="sub '+(category===k?'active':'')+'" data-act="category" data-kind="'+k+'">'+'<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.7" fill="none"><path d="'+subIcons[k]+'"/></svg>'+(k==='Creators'?'Content Creators':k)+'</button>').join(''):'')+
 link('Calendar')+link('Statistics')+link('Wanted','Wanted',0,['Wanted','Expiring Soon'].includes(view))+
 '<small>Activity</small>'+link('Queue','Queue',pairs.filter(([,v])=>active(v)).length,['Queue','Direct'].includes(view))+link('History','History',pairs.filter(([,v])=>v.Status==='Failed').length,['History','Completed','Failed'].includes(view))+
 '<hr>'+link('Settings','Settings',warnings,settings||system)+
 (settings||system?'<div class="nested">'+settingGroups.map(([title,keys])=>
  '<details class="settingsGroup" name="preferences"'+(keys.includes(view)?' open':'')+'><summary>'+sidebarIcon(groupIcons[title])+title+'</summary>'+
  keys.map(key=>link(key,settingCards.find(c=>c[0]===key)[1])).join('')+'</details>').join('')+'</div>':'')+(document.documentElement.dataset.accessMode==='protected'?link('logout','Sign out'):'')
 for(const b of $('nav').querySelectorAll('[data-act]')){
  if(b.classList.contains('active'))b.setAttribute('aria-current','page')
  b.title=b.textContent.trim()
  b.setAttribute('aria-label',b.title)
 }
 syncSidebar()
 $('fold').onclick=()=>{
  localStorage.setItem('playarr.slim',document.body.classList.contains('slim')?'no':'yes')
  syncSidebar()
 }
}
function relatedPages(){
 const tabs=['History','Completed','Failed'].includes(view)?['History','Completed','Failed']:['Wanted','Expiring Soon'].includes(view)?['Wanted','Expiring Soon']:['Queue','Direct'].includes(view)?['Queue','Direct']:[]
 if(!tabs.length)return ''
 if(tabs.includes('Queue'))return view==='Queue'?button('Direct','Custom Download'):button('Queue','Queue')
 return '<div class="activityTabs" role="group" aria-label="Activity views">'+tabs.map(x=>'<button data-act="'+x+'" aria-pressed="'+(x===view)+'">'+x+'</button>').join('')+'</div>'
}
const calModes=['Month','Week','Forecast','Day','Agenda']
let calMode=calModes.find(m=>m===localStorage.getItem('calendarView'))||'Month',calDate='',calFilter='All'
function calendar(pairs,today){
 const mode=calMode,month=mode==='Month',agenda=mode==='Agenda'
 const key=d=>d.toISOString().slice(0,10),date=s=>new Date(s+'T00:00:00Z')
 const add=(d,n)=>new Date(+d+n*86400000)
 const monday=d=>add(d,-((d.getUTCDay()+6)%7))
 const focus=date(calDate||today),y=focus.getUTCFullYear(),m=focus.getUTCMonth()
 const first=n=>new Date(Date.UTC(y,m+n,1))
 const start=month?monday(first(0)):mode==='Week'?monday(focus):mode==='Forecast'?add(focus,-1):focus
 const days=month?Math.ceil((first(1)-start)/604800000)*7:mode==='Week'?7:mode==='Forecast'?6:1
 const fmt=(d,opts)=>d.toLocaleDateString('en-US',{timeZone:'UTC',...opts})
 const full=d=>fmt(d,{dateStyle:'full'})
 const range=new Intl.DateTimeFormat('en-US',{timeZone:'UTC',dateStyle:'medium'})
 const heading=agenda?'Agenda':month?fmt(focus,{month:'long',year:'numeric'}):days===1?full(focus):range.formatRange(start,add(start,days-1))
 const periodStart=key(month?first(0):start),periodEnd=key(month?first(1):add(start,days))
 const clock=new Intl.DateTimeFormat(twelveHour?'en-US':'sv-SE',{hour:'2-digit',minute:'2-digit',hour12:twelveHour,timeZone:zone})
 const colors={'On air':'#efbd50',Unaired:'#7aa9dc',Unmonitored:'#85919d',Missing:'#e8666c',Downloading:'#b276ec',Downloaded:'#6bc384',Queued:'#e5b34d',Failed:'#f3845a','Streaming only':'#c794dc'}
 const groups=new Map()
 for(const [c,v] of pairs){
  const when=Date.parse(v.AirStamp),end=when+1000*v.Duration
  const day=Number.isFinite(when)?new Date(when).toLocaleDateString('sv-SE',{timeZone:zone}):v.AirDate
  if(!day||!/^\d{4}-\d\d-\d\d$/.test(day))continue
  if(!agenda&&(day<periodStart||day>=periodEnd))continue
  const state=colors[v.Status]?v.Status:when<=Date.now()&&end>Date.now()?'On air':day>today||when>Date.now()?'Unaired':c.Monitor&&!v.Skipped?'Missing':'Unmonitored'
  if(calFilter!=='All'&&calFilter!==state)continue
  if(!groups.has(day))groups.set(day,[])
  groups.get(day).push({c,v,state,when,end})
 }
 function entries(day){
  return (groups.get(day)||[]).sort((a,b)=>(a.when||0)-(b.when||0)||a.v.Episode-b.v.Episode).map(({c,v,state,when,end})=>{
   const name=episodeLabel(v)+v.Title,meta=[state,v.Episode===1?'Premiere':'',Number.isFinite(when)?clock.format(when)+(end>when?' – '+clock.format(end):''):v.Duration?Math.round(v.Duration/60)+' min':''].filter(Boolean).join(' · ')
   return '<button class="calEntry" data-act="videoDetails" data-c="'+esc(c.ID)+'" data-v="'+esc(v.ID)+'" style="border-left-color:'+colors[state]+'" title="'+esc(c.Title+' · '+name+' · '+meta)+'">'+(agenda&&v.Thumb?'<img alt="" loading="lazy" src="'+esc(v.Thumb)+'">':'')+'<b>'+esc(c.Title)+'</b><span>'+esc(name===c.Title?(c.Kind==='Movies'?'Movie':service(c)):name)+'</span><small>'+meta+'</small></button>'
  }).join('')
 }
 const dates=Array.from({length:days},(_,i)=>key(add(start,i)))
 const visible=agenda?[...groups.keys()].sort():dates.filter(d=>groups.has(d))
 const count=visible.reduce((n,d)=>n+groups.get(d).length,0)
 const dayList=keys=>keys.map(d=>`<section class="dayList"><h3>${full(date(d))}</h3>${entries(d)}</section>`).join('')
 const summary=count+' '+(count===1?'release':'releases')
 let body=''
 if(agenda){
  const cutoff=key(add(date(today),-1))
  body='<div class="agenda">'+dayList([...visible.filter(d=>d>=cutoff),...visible.filter(d=>d<cutoff).reverse()])+'</div>'
 }else if(days===1){
  body='<div class="agenda">'+entries(dates[0])+'</div>'
 }else{
  const cols=Math.min(7,days)
  body='<div class="calGrid '+(month?'monthly':'weekly')+'" style="--cols:'+cols+'">'
  for(const day of dates.slice(0,cols)){
   const d=date(day),offset=(d-date(today))/86400000
   const label=mode==='Forecast'&&Math.abs(offset)<=1?['Yesterday','Today','Tomorrow'][offset+1]:fmt(d,month?{weekday:'short'}:{weekday:'short',day:'numeric',month:'short'})
   body+='<div class="calHead">'+label+'</div>'
  }
  for(const day of dates){
   const d=date(day),events=groups.get(day)||[]
   const dots=[...new Set(events.map(e=>e.state))].slice(0,3).map(state=>'<i style="background:'+colors[state]+'"></i>').join('')
   body+=`<div class="calDay ${day===today?'current':''} ${month&&d.getUTCMonth()!==m?'adjacent':''}">
    ${month?`<button data-day="${day}" aria-label="${full(d)}${events.length?', '+events.length+' releases':''}" ${day===today?'aria-current="date"':''}>${d.getUTCDate()}<span class="dateDots" aria-hidden="true">${dots}</span></button>`:''}
    ${entries(day)}</div>`
  }
  body+='</div><div class="agenda compactAgenda">'+dayList(visible)+'</div>'
 }
 const controls=agenda?'':`<div class="dateControls">
  <button aria-label="Previous period" data-step="-1">‹</button><button data-step="0">Today</button><button aria-label="Next period" data-step="1">›</button>
  <input id="calDate" aria-label="Choose date" type="date" value="${key(focus)}">
 </div>`
 const empty=count?'':`<div class="calendarEmpty" role="status">${!pairs.length?'Add titles to see scheduled releases.':calFilter!=='All'?'No releases match this status.':agenda?'No release dates available yet.':'No releases scheduled for this period.'}
 ${calFilter!=='All'?'<button id="clearCalendar">Clear filter</button>':!pairs.length?button('Library','Open library'):''}</div>`
 main.innerHTML=`<div class="bar calendarBar"><h2>Calendar</h2><select aria-label="Filter by release status" id="calFilter"><option value="All">All statuses</option>${options(Object.keys(colors),calFilter)}</select></div>
 <section class="body calendar">
  <div class="calToolbar"><div class="calModes">${calModes.map(x=>'<button data-mode="'+x+'" aria-pressed="'+(x===mode)+'">'+x+'</button>').join('')}</div>${controls}</div>
  <div class="calHeading"><h2>${heading}</h2><small>${summary}</small></div>
  ${empty}${body}
  ${count&&month?'<div class="calLegend">'+Object.entries(colors).filter(([state])=>visible.some(d=>groups.get(d).some(e=>e.state===state))).map(([k,color])=>'<span style="border-left:4px solid '+color+'">'+k+'</span>').join('')+'</div>':''}
 </section>`
 if($('clearCalendar'))$('clearCalendar').onclick=()=>{calFilter='All';render()}
 const change=x=>{
  calMode=x
  localStorage.setItem('calendarView',x)
  render()
  main.scrollTop=0
  if(matchMedia('(max-width:760px)').matches)window.scrollTo(0,0)
 }
 main.querySelectorAll('[data-mode]').forEach(b=>b.onclick=()=>change(b.dataset.mode))
 main.querySelectorAll('[data-day]').forEach(b=>b.onclick=()=>{calDate=b.dataset.day;change('Day')})
 main.querySelectorAll('[data-step]').forEach(b=>{
  b.onclick=()=>{const n=Number(b.dataset.step);calDate=n?key(month?first(n):add(focus,n*days)):'';render()}
 })
 if(!agenda)$('calDate').onchange=e=>{if(e.target.value){calDate=e.target.value;render()}}
 $('calFilter').onchange=e=>{calFilter=e.target.value;render()}
}
let blockedConversions=new Map(), blockedSnapshot=""
function activityTable(data){
 const dateLabel=view==='Expiring Soon'?'Expires':view==='Wanted'?'Published':'Finished'
 const rows=data.map(([c,v])=>{
  const blocked=v.Status==="Processing"&&blockedConversions.get(jobKey(c.ID,v.ID))
  const finished=new Date(v.Finished*1000)
  const time=()=>finished.toLocaleTimeString(twelveHour?'en-US':'sv-SE',{timeZone:zone,hour:'2-digit',minute:'2-digit',hour12:twelveHour})
  const date=view==='Expiring Soon'?displayDate(v.Expires||''):view==='Wanted'?displayDate(v.AirDate||''):!v.Finished?'':view==='History'?time():displayTime(finished)
  const owner=c.Single?'Direct download':`<button data-act="open" data-c="${esc(c.ID)}">${esc(c.Title)}</button>`
  const name=episodeLabel(v)+v.Title
  const label=!c.Single&&name===c.Title?'View details':name
  const extra=v.Status==='Downloaded'?desk.stats(v):''
  const action=['Available','Failed'].includes(v.Status)?button('queue',v.Status==='Failed'?'Retry':'↓ Download'):v.Status==='Queued'&&view!=='Queue'?button('cancel','Cancel'):''
  return `<tr data-c="${esc(c.ID)}" data-v="${esc(v.ID)}">
   <td>${owner}</td>
   <td><button class="videoTitle" data-act="videoDetails" aria-label="Details for ${esc(name)}">${esc(label)}</button></td>
   <td title="${esc(v.Technical||'')}">${esc(v.Height?v.Height+'p':c.Profile||'Default')}</td>
   <td><span class="logLabel">${dateLabel} </span>${esc(date||'—')}</td>
   <td><span class="logStatus" data-state="${esc(blocked?.State||v.Status)}">${esc(blocked?"Conversion "+blocked.State.toLowerCase():displayStatus(v))}</span>
    ${blocked?"<small>"+esc(blocked.Detail)+" · See Queue</small>":""}
    ${extra?'<small>'+esc(extra)+'</small>':''}
    ${v.Error?'<small>'+esc(v.Error)+'</small><small>'+esc(errorAdvice(v))+'</small>':''}
   </td>
   <td>${playButton(v)}${action}</td>
  </tr>`
 }).join('')
 return `<div class="activityTable activityLog"><table><thead><tr><th>Library title</th><th>Video</th><th>Quality</th><th>${dateLabel}</th><th>Status</th><th aria-label="Actions"></th></tr></thead><tbody>${rows}</tbody></table></div>`
}
function collectionEmpty(page){
 const [title,description]={
  'Statistics':['No library statistics yet','Add a show, movie or creator to see your library breakdown.'],
  'History':['No download history yet','Finished downloads and failed attempts will appear here.'],
  'Wanted':['No videos waiting','Only available videos selected by monitoring appear here. Older videos are still available in the library.'],
  'Expiring Soon':['No upcoming expirations','Only confirmed expiry dates within '+expiryDays+' days appear here.']
 }[page]
 return '<div class="empty collectionEmpty"><h2>'+title+'</h2><p class="muted">'+description+'</p>'+button('Library','Open library')+'</div>'
}
function collection(pairs){
 const today=new Date().toLocaleDateString('sv-SE',{timeZone:zone})
 if(view==="Calendar")return calendar(pairs,today)
 const end=new Date(Date.now()+expiryDays*86400000).toLocaleDateString('sv-SE',{timeZone:zone})
 let body=''
 if(view==='Home')return home(pairs,today,end)
 if(view==='Statistics'){
 const titles=channels.filter(c=>!c.Single),videos=titles.flatMap(c=>c.Videos),done=videos.filter(v=>v.Status==='Downloaded')
 const metrics=[['Titles',titles.length],['Monitored',titles.filter(c=>c.Monitor).length],['Videos',videos.length],['Downloaded',done.length],['Available',videos.filter(v=>v.Status==='Available').length],['Known file size',done.some(v=>v.Bytes)?bytes(done.reduce((n,v)=>n+(v.Bytes||0),0)):'—']]
 if(!titles.length)body=collectionEmpty(view)
 else{
  const sections=[['Media type',titles.map(c=>c.Kind==='Creators'||!c.Kind?'Content Creators':c.Kind)],['Sources',titles.map(service)],['Quality profiles',titles.map(c=>c.Profile||'Default')],['Downloaded resolution',done.map(v=>v.Height?v.Height+'p':'Unknown')]]
  body='<div class="libraryStats"><div class="statTotals">'+metrics.map(([k,n])=>'<div><small>'+k+'</small><strong>'+esc(n.toLocaleString())+'</strong></div>').join('')+'</div>'+arrUI.insights(titles.flatMap(c=>c.Videos.map(v=>({c,v}))),false)+'<div class="statGroups">'
  for(const [title,values] of sections){
   const counts=new Map()
   for(const v of values)counts.set(v,(counts.get(v)||0)+1)
   const rows=[...counts].sort((a,b)=>b[1]-a[1]).map(([key,n])=>{
    const percent=100*n/values.length
    return `<div class="statLine"><span>${esc(key)}</span><b>${n.toLocaleString()}</b><small>${Math.round(percent)}%</small>
     <div aria-hidden="true"><i style="width:${percent}%"></i></div></div>`
   }).join('')
   body+='<section><h3>'+title+'</h3>'+(rows||'<p class="muted">'+(title==='Downloaded resolution'?'No downloads yet.':'No videos yet.')+'</p>')+'</section>'
  }
  body+='</div></div>'
 }
 }else{
 const data=pairs.filter(([c,v])=>(
 view==='History'?v.Finished:view==='Wanted'?v.Status==='Available'&&v.Wanted:v.Expires&&v.Expires>=today&&v.Expires<=end))
 data.sort(([c,a],[d,b])=>view==='History'?b.Finished-a.Finished:view==='Wanted'?c.Title.localeCompare(d.Title):a.Expires.localeCompare(b.Expires))
 if(data.length&&view==='History'){
 const groups=new Map()
 for(const pair of data){
 const stamp=new Date(pair[1].Finished*1000).toLocaleDateString('sv-SE',{timeZone:zone})
 if(!groups.has(stamp))groups.set(stamp,[])
 groups.get(stamp).push(pair)
 }
 body=[...groups].map(([day,items])=>'<h3 class="logDay">'+esc(displayDate(day))+'</h3>'+activityTable(items)).join('')
 }else if(data.length)body=activityTable(data)
 if(!body)body=collectionEmpty(view)
 }
 main.innerHTML='<div class="bar"><h2>'+view+'</h2>'+relatedPages()+'</div><div class="body">'+body+'</div>'
}
function readFields(host,d){
 for(const f of host.querySelectorAll('[name]'))d[f.name]=f.type==='checkbox'?f.checked:f.type==='number'?Number(f.value):f.value.trim()
}
function monitorModes(kind){
 return ['Off','Future','All','Missing',...(kind==='Movies'?[]:['Recent']),...(kind==='TV Shows'?['Pilot']:[])]
}
async function configureItem(c,monitorOnly=false,fix=false){
 const {Pref:p}=await sys('get'),tv=c.Kind==='TV Shows',movie=c.Kind==='Movies'
 const modes=monitorModes(c.Kind)
 const limited=['First season','Latest season'].includes(c.Mode)
 const current=c.Monitor&&!limited?c.Mode||'Future':'Off'
 if(!modes.includes(current))modes.push(current)
 modal.innerHTML='<h2>'+(monitorOnly?'Monitor':'Edit')+' · '+esc(c.Title)+'</h2>'+(!monitorOnly&&(tv||movie)?'<h3>External IDs</h3>'+ctl('TVDB','TheTVDB ID',String(c.Details?.Externals?.TheTVDB||''))+ctl('TMDB','TheMovieDB ID',String(c.Details?.Externals?.TMDB||''))+(movie?movieInputs(c):ctl('IMDb','IMDb ID',c.Details?.Externals?.IMDB||''))+'<small>Enter numeric IDs for TheTVDB and TheMovieDB. IMDb IDs start with tt. Clear an override to allow future matches.</small>':'')+(monitorOnly?ctl('Monitor','Monitoring',current,modes)+'<p class="muted">All queues available and newly discovered videos. Missing fills gaps on disk scans.'+(!movie?' Future queues new discoveries. Recent covers the last 30 days.':'')+' Saving may queue downloads immediately. Off leaves current jobs alone.</p>':'')+(monitorOnly?'':ctl('Destination','Storage path',mediaPath(c))+'<small>Choose a new folder name under the current or configured media root. Saving moves the entire folder on the same filesystem.</small>')+(monitorOnly?'':ctl('Profile','Quality profile',c.Profile,['',...p.Profiles.map(x=>x.Name)])+'<small>Blank uses '+esc(p.Default)+'</small>'+ctl('Tags','Tags, comma separated',c.Tags)+(tv?ctl('NamingStyle','Naming style',c.NamingStyle||'Standard',['Standard','Daily','Documentary'])+ctl('SeasonFolders','Use season folders for new files',c.SeasonFolders??p.Seasons,'checkbox'):''))+'<div class="actions">'+button('close','Cancel')+'<button id="saveItem" class="primary">Save</button></div>'
 modal.querySelector('.actions').insertAdjacentHTML('beforebegin',libraryOptions(c,monitorOnly))
 showDrawer()
 if(!monitorOnly&&(tv||movie)){
  matchEditor(c)
  if(fix){const details=modal.querySelector('[name=TVDB]').closest('label').previousElementSibling;details.open=true;details.querySelector('input').focus()}
 }
 if(!monitorOnly){
  const remove=document.createElement('button')
  remove.type='button';remove.className='danger';remove.textContent='Remove from library…'
  remove.style.marginRight='auto'
  $('saveItem').parentElement.prepend(remove)
  remove.onclick=async()=>{
   if(!await arrConfirm('Remove from library','Remove '+c.Title+' from the library and stop monitoring? Files will stay on disk.'))return
   remove.disabled=true
   try{
    await api('delete',{Channel:c.ID})
    modal.close()
    if(channel===c.ID)channel=''
    await sync(true)
   }catch(e){error(e)}finally{remove.disabled=false}
  }
 }
 $('saveItem').onclick=async()=>{
 const q={ID:c.ID,Profile:c.Profile,Tags:c.Tags,Name:''}
 readFields(modal,q)
 if(!monitorOnly)q.KeepMonitoring=true
 if(monitorOnly)q.Filter={Include:q.Include,Exclude:q.Exclude,Since:q.Since,MinMinutes:q.MinMinutes,MaxMinutes:q.MaxMinutes}
 if(monitorOnly&&c.Monitor&&(c.Watch||limited)&&!await ask('Saving replaces the previous season limit ('+(c.Watch||c.Mode)+') with title monitoring set to '+q.Monitor+'. Continue?'))return
 if(!monitorOnly&&q.Destination!==mediaPath(c)){
  const i=q.Destination.lastIndexOf('/')
  if(i<1||!q.Destination.slice(i+1))return arrConfirm('Invalid path','Enter an absolute path including the new folder name.')
  q.Root=q.Destination.slice(0,i);q.Folder=q.Destination.slice(i+1)
  if(!await ask('Move the entire folder from '+mediaPath(c)+' to '+q.Destination+'?'))return
 }
 delete q.Destination
 try{await sys('item',q);modal.close();await sync(true)}catch(e){let msg=modal.querySelector('[role=alert]');if(!msg){msg=document.createElement('p');msg.setAttribute('role','alert');modal.querySelector('.actions').before(msg)}msg.textContent=e.message;msg.scrollIntoView({block:'center'})}
 }
}
function movieInputs(c){return ctl('IMDb','IMDb ID',c.Details?.Externals?.IMDB||'')+ctl('Year','Release year',c.Details?.Premiered?.slice(0,4)||'')}
function saveBlob(blob,name){
 const a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000)
}
async function dashboard(key){
 channel='';view=key;render();main.scrollTop=0
 const isConfig=configPages.includes(key)
 const head='Settings'
 main.innerHTML='<div class="bar sticky"><h2>'+head+' · '+(key==='Downloads'?'Media Management':key==='Providers'?'Services':key==='Profiles'?'Quality':key)+'</h2><div class="actions" id="tools"></div></div><div id="dash" class="body workspace">Loading…</div>'
 const host=$('dash'),tools=$('tools')
 try{
 const state=await sys('get'),p=state.Pref
 if(!host.isConnected)return
 zone=p.Zone
 const stamp=t=>!t||t.startsWith('0001')?'—':displayTime(new Date(t))
 function action(text,fn,parent=tools){
 const b=document.createElement('button');b.textContent=text;parent.append(b)
 b.onclick=async()=>{b.disabled=true;try{await fn()}catch(e){error(e)}finally{b.disabled=false}}
 return b
 }
 function run(name){return async()=>{await sys('run',{Name:name});if(host.isConnected)await dashboard(key)}}
 if(['General','Downloads','Profiles'].includes(key))tools.insertAdjacentHTML('beforeend',advancedButton())
 if(!isConfig&&key!=='Updates')action('Refresh',()=>dashboard(key))
 if(key==='Status'){
 tools.insertAdjacentHTML('beforeend','<button data-reports>Library activity</button><button data-cache-tools>Cache</button><button data-audit-disk>Check files</button><button data-health>Live health</button>')
 action('Check database',async()=>{const d=await sys('diagnostics');if(d.Database!=='ok')throw Error('Database check failed');notifySuccess('Database check passed')})
 action('Download diagnostics',async()=>{const d=await sys('diagnostics');saveBlob(new Blob([JSON.stringify(d,null,2)],{type:'application/json'}),'playarr-diagnostics.json')})
 const d=await sys('status')
 warnings=d.Issues?.length||0
 host.innerHTML=group('Health',warnings?d.Issues.map(x=>line('Warning',esc(x))).join(''):line('Healthy','Storage and tool checks passed'))+button('Logs','View logs')+button('Updates','System updates')+group('Disk space','<div class="diskRow diskHeading"><span>Location</span><span>Free</span><span>Total</span><span>Used</span></div>'+d.Disks.map(x=>'<div class="diskRow"><span>'+esc(x.Name)+'<small>'+esc(x.Path)+'</small></span><span>'+bytes(x.Free)+'</span><span>'+bytes(x.Total)+'</span><progress aria-label="Space used" max="'+(x.Total||1)+'" value="'+(x.Total-x.Free)+'"></progress></div>').join('')+'<p>Paths on the same volume share free space.</p>')+group('About',line('PlayArr',state.Version)+line('Platform',esc(d.Platform))+line('Runtime',esc(d.Runtime||'Go'))+line('Database',esc(d.Database||'SQLite'))+line('App data',esc(d.Config||'—'))+line('DSM HTTPS port',esc(d.Port))+line('Uptime',d.Uptime)+Object.entries(d.Tools).map(([k,v])=>line(k,esc(v||'Unavailable'))).join(''))
 if(host.isConnected)render()
 }else if(key==='Tasks'){
 host.innerHTML='<h2>Scheduled tasks</h2><p>Intervals are in minutes. Enter 0 to disable the schedule.</p><div class="activityTable"><table><thead><tr><th>Name</th><th>Interval</th><th>Last execution</th><th>Duration</th><th>Next execution</th><th></th></tr></thead><tbody></tbody></table></div>'
 for(const [k,t] of Object.entries(state.Tasks)){
 const el=document.createElement('tr')
 el.innerHTML='<td title="'+esc(t.Result||'')+'">'+esc(k)+'</td><td><input style="width:95px" aria-label="'+esc(k)+' interval" name="'+esc(k)+'" type="number" min="0" value="'+p.Minutes[k]+'"></td><td>'+stamp(t.Last)+'</td><td>'+esc(t.Duration||'—')+'</td><td>'+stamp(t.Next)+'</td><td></td>'
 host.querySelector('tbody').append(el);action(t.Running?'Running…':'↻ Run now',run(k),el.lastChild).disabled=t.Running
 }
 action('Save intervals',async()=>{readFields(host,p.Minutes);await sys('save',{Pref:p});await dashboard(key)})
 }else if(key==='Backups'){
 action('Back up now',run('Backup'))
 host.innerHTML='<h2>Database snapshots</h2><p>Includes the library, profiles, events and settings. Store downloads privately. Media and separate credentials are excluded.</p>'
 for(const name of (state.Backups||[]).reverse())action(name,async()=>{
 const r=await fetch('api/system',{method:'POST',headers:{'X-PlayArr':'1'},body:JSON.stringify({Action:'backup',File:name})})
 if(!r.ok)throw Error(await r.text());saveBlob(await r.blob(),name)
 },host)
 }else if(key==='Updates'){
 host.innerHTML='<div id="releasePanel"></div><h3>Download tools</h3><p class="muted">Manage FFmpeg in DSM Package Center.</p><div id="toolNote" role="status"></div><div id="toolRows"></div>'
 updatePanel($('releasePanel'),'playarr',state.Version)
 loadToolVersions(stamp)
 const history=await sys('events')
 if(Array.isArray(history)&&host.isConnected)host.insertAdjacentHTML('beforeend',group('Update history',history.filter(x=>x.Component==='Tools'||x.Component==='Updates').slice(0,20).map(x=>line(displayTime(new Date(x.Time*1000)),esc(x.Message))).join('')||'No updates recorded'))
 }else if(key==='Recycle Bin'){
 const entries=channels.flatMap(c=>(c.Bin||[]).map(r=>[c,r]))
 host.innerHTML=group('Removed videos',entries.map(([c,r],i)=>'<div class="spread"><div>'+esc(c.Title)+' · '+esc(r.File)+'<br><small>Expires '+esc(displayTime(new Date(r.Until*1000)))+'</small></div><button data-restore="'+i+'">Restore</button><button data-forget="'+i+'">Forget missing file</button></div>').join('')||'The recycle bin is empty. Set retention in Media Management.')
 host.onclick=async e=>{
 if(e.target.dataset.forget!==undefined){
 const [c,r]=entries[e.target.dataset.forget]
 if(!await ask('Forget the record for '+r.File+'? Check that storage is mounted first. This only removes a missing entry.'))return
 try{await sys('forgetMissing',{ID:c.ID,File:r.Token});await sync(true);await dashboard(key);notifySuccess('Missing entry removed')}catch(err){error(err)}
 return
 }
 if(!e.target.dataset.restore)return
 const [c,r]=entries[e.target.dataset.restore]
 try{await sys('restoreFile',{ID:c.ID,File:r.Token});await sync(true);await dashboard(key);notifySuccess('File restored')}catch(err){error(err)}
 }
 }else if(key==='Logs'||key==='Events'){
 let events=await sys('events')||[]
 host.innerHTML='<div class="searchLine"><input id="terms" placeholder="Filter component or message"><select id="severity">'+options(['All','Info','Error'],p.Level==='Error'?'Error':'All')+'</select></div><section id="rows"></section>'
 const rows=host.querySelector('#rows'),terms=host.querySelector('#terms'),sev=host.querySelector('#severity')
 const filtered=()=>events.filter(x=>(sev.value==='All'||x.Level===sev.value)&&(x.Component+' '+x.Message).toLowerCase().includes(terms.value.toLowerCase()))
 const redraw=()=>rows.innerHTML=filtered().map(x=>line(stamp(new Date(x.Time*1000).toISOString()),'<details><summary class="'+(x.Level==='Error'?'danger':'')+'">'+esc(x.Level+' · '+x.Component)+'</summary>'+esc(x.Message)+(/permission denied/i.test(x.Message)?'<p>Check write access on the saved title path. Changing defaults leaves existing titles in place.</p>'+button('settings','Root folders'):'')+'</details>')).join('')||'No events'
 terms.oninput=sev.onchange=redraw;redraw()
 if(key==='Logs'){
 let live=false
 action('Toggle live log',async()=>{
 live=!live
 const liveRefresh=async()=>{
 if(!host.isConnected||!live)return
 try{events=await sys('events')||[];redraw()}catch(e){live=false;error(e)}
 if(live)setTimeout(liveRefresh,4000)
 }
 if(live)liveRefresh()
 notifySuccess(live?'Live log enabled':'Live log paused')
 })
 }
 action('Download log',()=>saveBlob(new Blob([filtered().map(x=>JSON.stringify(x)).join('\n')]),'playarr.log'))
 }else{
 const field=(k,title,type)=>ctl(k,title,p[k],type)
 const save=async()=>{
 const invalid=host.querySelector('input:invalid,select:invalid')
 if(invalid){invalid.reportValidity();return}
 if(key==='General')p.Minutes.Backup=Math.round(Number($('backupDays').value)*1440);readFields(host,p);if(key==='Profiles'){for(const input of host.querySelectorAll('[data-resolution]'))p.Labels[input.dataset.resolution]=input.value.trim()||input.dataset.resolution}if(key==='Downloads'){
 const fields=[...host.querySelectorAll('[data-root]')]
 if(fields.some(el=>el.value.trim()!==el.defaultValue)){
  const affected=fields.filter(el=>rootsUI[el.dataset.root]&&el.value.trim().replace(/\/+$/,'')!==el.defaultValue.trim().replace(/\/+$/,'')).map(el=>rootsUI[el.dataset.root])
  if(affected.length&&!window.confirm('Change root folders for '+affected.join(', ')+'? This removes all entries and queued downloads for these types. Files stay in place. Import titles manually from the new folders.'))return
  storage=await api('storage',Object.fromEntries(fields.map(el=>[el.dataset.root,el.value.trim()])))
  for(const el of fields)el.defaultValue=el.value.trim()
  if(affected.length)await sync(true)
 }
 if(p.followSubProfile)p.DownloadSubtitles=null;delete p.followSubProfile}p.ExpiryDays=Number(p.ExpiryDays||0);await sys('save',{Pref:p});disabledSources=p.Disabled||{};expiryDays=p.ExpiryDays||30;zone=p.Zone;dateFormat=p.DateFormat;twelveHour=p.TwelveHour;relativeDates=p.RelativeDates;document.body.classList.toggle('compact',p.Compact);document.title=p.Name;await dashboard(key)}
 const submit=action('Save changes',save);submit.disabled=true
 const cancel=action('Cancel',()=>dashboard(key))
 const status=document.createElement('small');status.setAttribute('role','status');tools.prepend(status)
 const changed=()=>{cancel.hidden=!submit.isConnected||submit.disabled;status.textContent=cancel.hidden?'':'Unsaved changes'}
 new MutationObserver(changed).observe(tools,{subtree:true,attributes:true,attributeFilter:['disabled']})
 changed()
 queueMicrotask(changed)
 host.oninput=()=>submit.disabled=false
 if(key==='Providers'){
 const health=await sys('providers')
 const credentials=await api('connect')
 const secret=(k,title)=>'<label>'+title+'<input autocomplete="new-password" type="password" data-secret="'+k+'" placeholder="'+(credentials[k]?'Saved · leave blank to keep':'Optional')+'"></label>'+(credentials[k]?'<label>Remove saved credential<input type="checkbox" id="'+k+'Remove"></label>':'<input type="hidden" id="'+k+'Remove">')
 submit.remove()
 host.innerHTML='<div class="arrServers" id="sourceCards"><button type="button" class="arrAdd" id="addService"><strong>＋</strong>Add service</button></div>'+group('Movie metadata',secret('OMDb','OMDb API key for ratings and credits')+'<button id="saveKey">Save API key</button>')+group('Provider health',serviceNames.map(k=>{
 const h=health.History?.[k]
 return line(k,esc(health.Checks[k]||'Not checked')+(h?' · '+h.OK+' of '+h.Count+' checks passed'+(h.Last?' · Last success '+displayTime(new Date(h.Last*1000)):''):'')+(k==='YouTube'?'':' · Catalogue '+stamp(health.Catalogue[k])))
 }).join('')+line('TV4 account',health.Token?(health.Expires?'Token expiry '+displayTime(new Date(health.Expires*1000)):'Token configured'):'No token')+line('TV4 playback',esc(health.Checks.Playback||'Access depends on the programme'))+line('Download speed',esc(health.Speed||'Idle'))+line('Free space',bytes(health.Free)))+group('Request limits',Object.entries(health.Pacing||{}).map(([k,v])=>line(k,esc(v))).join('')+'<small>Shared across imports, searches and scheduled tasks. Refresh status to check cooldowns.</small>')
 async function saveSecret(parent){
 const input=parent.querySelector('[data-secret]')
 if(input&&(input.value.trim()||$(input.dataset.secret+'Remove').checked))await api('connect',{Action:'save',[input.dataset.secret]:input.value.trim()})
 }
 $('saveKey').onclick=async()=>{try{await saveSecret(host);await dashboard(key)}catch(e){error(e)}}
 const choices=[]
 for(const k of serviceNames){
 const rule=p.Sources?.[k]||{},enabled=!p.Disabled?.[k]
 const card=document.createElement('button');card.className='tile';card.dataset.source=k
 const added=p.AddedServices?.[k]??(enabled||!!p.Sources?.[k]||(k==='TV4 Play'&&credentials.TV4Token))
 if(!added)choices.push([k,()=>card.click()])
 if(added)$('addService').before(card)
 card.innerHTML='<b>'+k+'</b><p>'+(enabled?'● Enabled':'○ Disabled')+' · '+(rule.Parallel||1)+' parallel · Priority '+(rule.Priority||25)+'</p>'+[k==='Vimeo'?'Experimental · Public links':linkOnly(k)?'Public links':!rule.NoSearch&&'Interactive search',!rule.NoAuto&&'Automatic',p.Minutes[k]&&p.Minutes[k]+' min',!rule.NoUpgrades&&'Upgrade checks',p.Provider?.[k]||'Default profile'].filter(Boolean).map(x=>'<span class="eventTag">'+esc(x)+'</span>').join('')
 card.onclick=()=>{
 const toggle=(name,label,on)=>ctl(name,label,on,'checkbox')
 modal.innerHTML='<h2>'+(added?'Edit':'Add')+' service · '+k+'</h2>'+(k==='TV4 Play'?secret('TV4Token','TV4 Play token'):'')+toggle('Enabled','Enabled',!added||enabled)+'<small>Disabling pauses queued jobs. Running jobs can finish.</small><h3>Search and monitoring</h3>'+(linkOnly(k)?'<small>Paste a public link in Add New. Only add videos you have permission to save. No account is used. Regional restrictions apply.</small>':toggle('Search','Interactive search',!rule.NoSearch)+'<small>Show results in Add New and Library Import. Direct links still work.</small>')+toggle('Auto','Automatic discovery and downloads',!rule.NoAuto)+toggle('Upgrades','Check for profile upgrades',!rule.NoUpgrades)+ctl('Interval','Refresh monitored titles every (minutes, 0 disables)',p.Minutes[k]??60,'number')+'<h3>Downloads</h3>'+sourceOptions(k,rule)+ctl('Profile','Default quality profile',p.Provider?.[k],['',...p.Profiles.map(x=>x.Name)])+(k==='YouTube'?'<h3>Discovery and metadata</h3>'+ctl('YouTubeCache','Search cache (minutes)',rule.YouTubeCache??15,'number')+ctl('PreviewCache','Channel and playlist cache (minutes)',rule.PreviewCache??5,'number')+ctl('YouTubeLookupGap','Minimum time between lookups (seconds)',rule.YouTubeLookupGap??2,'number')+'<small>Cache for 0–1440 minutes and wait 0–10 seconds. Set either to 0 to turn it off. Cached results appear immediately.</small><h3>Downloads</h3>'+ctl('YouTubeDelay','Wait between videos (seconds)',rule.YouTubeDelay??120,'number')+'<small>0–3600 seconds. A delay runs one YouTube download at a time. Set 0 to use parallel downloads.</small>':'')+ctl('Parallel','Parallel downloads for '+k,rule.Parallel||1,'number')+'<small>1–4 files at a time for this service. Lowering the limit lets active downloads finish.</small>'+ctl('Priority','Queue priority (1 highest, 50 lowest)',rule.Priority||25,'number')+'<small>Expiring videos take precedence.</small>'+ctl('MaxAge','Maximum age for automatic downloads (days, 0 unlimited)',rule.MaxAge||0,'number')+ctl('Tags','Automatic downloads require any of these tags',rule.Tags||'')+'<small>Separate tags with commas. Blank allows all titles.</small>'+'<p id="sourceResult" role="status"></p><footer class="actions"><button id="testSource">Test connection</button>'+button('close','Cancel')+'<button id="saveSource" class="primary">Save</button></footer>'
 showDrawer()
 if(k==='YouTube')arrUI.youtubeAccess(modal,false)
 const result=$('sourceResult')
 if(added){
 const remove=document.createElement('button')
 remove.textContent='Remove service'
 modal.querySelector('footer').prepend(remove)
 remove.onclick=async()=>{
 if(!await ask('Disable and remove '+k+'? Saved preferences and credentials will be kept.'))return
 const updated=structuredClone(p)
 ;(updated.AddedServices??={})[k]=false
 ;(updated.Disabled??={})[k]=true
 try{await sys('save',{Pref:updated});disabledSources=updated.Disabled;modal.close();await dashboard(key)}catch(e){result.textContent=e.message}
 }
 }
 $('testSource').onclick=async()=>{result.textContent='Connecting…';try{await sys('provider',{Name:k});result.textContent='Website reachable. Playback access was not tested.'}catch(e){result.textContent=e.message}}
 $('saveSource').onclick=async()=>{
 const x={};readFields(modal,x)
 if(k==='YouTube'&&['YouTubeCache','PreviewCache','YouTubeLookupGap'].some(field=>!modal.querySelector('[name="'+field+'"]').value||!Number.isInteger(x[field])||x[field]<0||x[field]>(field==='YouTubeLookupGap'?10:1440))){result.textContent='Enter whole minutes (0–1440) and seconds (0–10).';return}
 if(k==='YouTube'&&(!Number.isInteger(x.YouTubeDelay)||x.YouTubeDelay<0||x.YouTubeDelay>3600)){result.textContent='Choose 0 to 3600 whole seconds.';return}
 if(!Number.isInteger(x.Parallel)||x.Parallel<1||x.Parallel>4){result.textContent='Choose 1 to 4 parallel downloads.';return}
 if(!Number.isInteger(x.Priority)||x.Priority<1||x.Priority>50||!Number.isInteger(x.Interval)||x.Interval<0||x.Interval>525600||!Number.isInteger(x.MaxAge)||x.MaxAge<0||x.MaxAge>36500){result.textContent='Check priority, interval and maximum age.';return}
 const updated=structuredClone(p)
 ;(updated.AddedServices??={})[k]=true
 ;(updated.Disabled??={})[k]=!x.Enabled
 ;(updated.Provider??={})[k]=x.Profile
 ;(updated.Sources??={})[k]={YouTubeCache:x.YouTubeCache,PreviewCache:x.PreviewCache,YouTubeLookupGap:x.YouTubeLookupGap,YouTubeDelay:x.YouTubeDelay,Cooldown:x.Cooldown,Paused:x.Paused,FromHour:x.FromHour,ToHour:x.ToHour,Retries:x.Retries,RetryMinutes:x.RetryMinutes,RateKiB:x.RateKiB||0,NoSearch:!x.Search,NoAuto:!x.Auto,NoUpgrades:!x.Upgrades,Tags:x.Tags,Parallel:x.Parallel,Priority:x.Priority,MaxAge:x.MaxAge}
 updated.Minutes[k]=x.Interval
 try{await saveSecret(modal);await sys('save',{Pref:updated});disabledSources=updated.Disabled;sourceRules=updated.Sources;modal.close();await dashboard(key)}catch(e){result.textContent=e.message}
 }
 }
 }
 $('addService').hidden=!choices.length
 $('addService').onclick=()=>settingsPicker('Add service',choices)
 action('Refresh status',()=>dashboard(key),host)
 if(health.Token)action('Check TV4 playback',async()=>{await sys('access');await dashboard(key)},host)
 host.insertAdjacentHTML('beforeend',group('Recent catalogue matches',(health.Matches||[]).map(x=>line(x.Folder,'<a target="_blank" rel="noopener" href="'+esc(x.URL)+'">'+esc(x.Service)+' ↗</a>')).join('')||'Run Scan in System → Tasks to check folders.'))
 for(const name of ['TVmaze'])action('Test '+name,async()=>{await sys('provider',{Name:name});await dashboard(key);error({message:name+' reachable'})},host)
 }else if(key==='Profiles'){
 host.innerHTML=group('New downloads','<label>Default quality<select name="Default"></select></label><small>Best available uses the highest available resolution. A limit allows lower resolutions when needed. Individual titles and sources can override this setting.</small>')+
 '<button type="button" data-act="Transcoding">Video conversion rules</button>'+
 '<h3>Video profiles</h3><div class="grid profileGrid arrProfiles"></div><h3>Audio</h3><div class="audioProfiles"></div>'+
 '<details class="arrAdvanced"><summary>Episode filename labels</summary><p>Use {quality} in the episode filename to include the measured resolution. These labels only affect file naming.</p>'+
 Object.entries(p.Labels||{}).sort(([a],[b])=>parseInt(a)-parseInt(b)).map(([k,v])=>'<label>'+esc(k)+'<input data-resolution="'+esc(k)+'" value="'+esc(v)+'" placeholder="'+esc(k)+'"></label>').join('')+
 '<button type="button" id="resetLabels">Use plain resolutions</button></details>'
 const defaultField=host.querySelector('[name=Default]')
 defaultField.onchange=()=>{p.Default=defaultField.value;draw()}
 $('resetLabels').onclick=()=>{for(const input of host.querySelectorAll('[data-resolution]'))input.value=input.dataset.resolution;submit.disabled=false}
 const draw=()=>{
 defaultField.innerHTML=options(p.Profiles.map(x=>x.Name),p.Default)
 const grid=host.querySelector('.arrProfiles'),audio=host.querySelector('.audioProfiles')
 grid.replaceChildren();audio.replaceChildren()
 function edit(i){
 const x={...(p.Profiles[i]||{Container:'mp4',Codec:'h264'})}
 const f=(k,title,t)=>ctl(k,title,x[k],t)
 const heights=arrUI.resolutions(x.Max)
 modal.innerHTML='<h2>Video profile</h2>'+f('Name','Name')+
 '<label>Output<select name="Container">'+[['mkv','MKV video'],['mp4','MP4 video']].map(([value,label])=>'<option value="'+value+'" '+(x.Container===value?'selected':'')+'>'+label+'</option>').join('')+'</select></label>'+
 '<label data-video>Maximum resolution<select name="Max">'+heights.map(([n,label])=>'<option value="'+n+'" '+(n===(x.Max||0)?'selected':'')+'>'+label+'</option>').join('')+'</select></label>'+
 '<details class="arrAdvanced"><summary>Language and subtitles</summary>'+f('Audio','Audio language code')+f('Subs','Subtitle languages, e.g. sv,en')+f('External','Save separate subtitle files','checkbox')+f('AutoSubs','Include automatic subtitles','checkbox')+'<button type="button" id="swedish">Prefer Swedish audio and subtitles</button></details>'+
 '<details class="arrAdvanced" data-video><summary>Video preferences and upgrades</summary>'+f('Min','Minimum height in pixels (0 for any)','number')+f('FPS','Maximum frame rate (0 for any)','number')+f('HDR','Dynamic range',['','SDR','HDR'])+f('Codec','Preferred video codec',['','h264','hevc','av1','vp9'])+'<small>H.264 prefers AVC with AAC for Plex and Apple TV, even at a lower resolution. Clear the codec preference to prioritize resolution.</small>'+f('Notify','Check for higher resolution','checkbox')+f('Improvement','Minimum increase in vertical pixels','number')+f('AutoUpgrade','Replace lower resolution files, including imports','checkbox')+'<small>Requires a higher resolution and the same container. Allow space for a hidden backup beside each original.</small></details>'+
 '<details class="arrAdvanced"><summary>Limits and priorities</summary>'+f('Size','Maximum MiB','number')+f('Rate','Limit KiB/s','number')+f('CodecScore','Video priority','number')+f('AudioScore','Audio priority','number')+'</details><small role="alert"></small><div class="actions">'+button('close','Cancel')+'<button id="applyProfile" class="primary">Apply</button></div>'
 if(advanced)modal.querySelectorAll('details').forEach(el=>el.open=true)
 showDrawer()
 $('swedish').onclick=()=>{modal.querySelector('[name=Audio]').value='sv';modal.querySelector('[name=Subs]').value='sv';modal.querySelector('[name=AudioScore]').value=Number(modal.querySelector('[name=CodecScore]').value)+1}
 $('applyProfile').onclick=()=>{readFields(modal,x);x.Max=Number(x.Max)
 const alert=modal.querySelector('[role=alert]')
 if(!x.Name||p.Profiles.some((v,j)=>j!==i&&v.Name===x.Name)){alert.textContent='Enter a unique profile name.';modal.querySelector('input').focus();return}

 if(x.Min&&x.Max&&x.Min>x.Max){modal.querySelector('details[data-video]').open=true;alert.textContent='Choose a minimum height within the resolution limit.';return}
 if(p.Profiles[i]?.Name===p.Default)p.Default=x.Name
 for(const k in p.Provider)if(p.Provider[k]===p.Profiles[i]?.Name)p.Provider[k]=x.Name
 p.Profiles[i]=x;submit.disabled=false;modal.close();draw()}
 }
 p.Profiles.forEach((v,i)=>{
 if(v.Container==='audio'){
  const row=document.createElement('div')
  row.innerHTML='<strong>'+esc(v.Name)+'</strong><span>M4A'+(v.Name===p.Default?' · Default':'')+' · Read-only</span>'
  audio.append(row)
  return
 }
 const b=action('',()=>edit(i),grid);b.className='tile'
 const resolution=[
 v.Min&&v.Min===v.Max?v.Min+'p':v.Min&&v.Max?v.Min+'–'+v.Max+'p':v.Min?'At least '+v.Min+'p':v.Max?'Up to '+v.Max+'p':'Best available',
 v.Container.toUpperCase()].join(' · ')
 b.innerHTML='<b>'+esc(v.Name)+'</b><small>'+esc(resolution.startsWith(v.Name+' · ')?resolution.slice(v.Name.length+3):resolution)+'</small>'+[v.Name===p.Default&&'Default',v.AutoUpgrade?'Auto upgrade':v.Notify?'Upgrade alerts':'',v.Audio,v.HDR,v.Codec].filter(Boolean).map(t=>'<span class="eventTag">'+esc(t)+'</span>').join('')
 })
 action('＋ Add video profile',()=>edit(p.Profiles.length),grid).className='addProfile'
 };draw()
 }else if(key==='General'){
 host.innerHTML=group('Host',field('Name','Instance name')+'<details><summary>Show advanced</summary>'+field('Base','Additional URL base, e.g. /media')+field('Hosts','Allowed hostnames or IPs, comma separated')+field('Feed','Optional HTTPS release feed')+'</details>')+group('Logging and retention',field('Level','Default event filter',['Info','Error'])+field('LogDays','Event retention in days','number')+'<label>Backup interval in days (0 disables)<input type="number" step="any" min="0" max="365" id="backupDays" value="'+(p.Minutes.Backup/1440)+'"></label>'+field('Keep','Backup retention in days','number'))+button('access','Authentication & API')
 host.querySelector('details').open=advanced
 const d=await sys('status')
 if(d.DSM&&host.isConnected){
 host.querySelector('details').insertAdjacentHTML('beforeend','<label>HTTPS port · requires package restart<input id="dsmPort" type="number" value="'+Number(d.Port)+'"></label>')
 action('Save port',async()=>{await sys('port',{Name:$('dsmPort').value});error({message:'Restart PlayArr in Package Center'})},host.querySelector('details'))
 }
 }else if(key==='Downloads'){
 host.innerHTML=mediaFolders()+group('Subtitles',field('DownloadSubtitles','Download and import subtitles','checkbox')+'<small>Save separate files beside new videos, such as Episode.sv.srt and Episode.en.srt. Leave languages blank for provider and profile defaults. Unknown language uses und.</small>'+field('SubtitleLanguages','Languages in preferred order, e.g. sv,en')+ctl('followSubProfile','Use quality profile settings instead',p.DownloadSubtitles==null&&p.Profiles.some(x=>x.Subs),'checkbox'))+group('File management',field('SaveArt','Save available posters and thumbnails with new downloads','checkbox')+field('CleanSeasons','Remove empty numbered season folders on scan (excluding imported shows)','checkbox')+field('RecycleDays','Recycle removed videos for this many days (0 deletes immediately, up to 365)','number')+field('WriteNFO','Write NFO metadata alongside new downloads','checkbox')+field('MinMiB','Minimum file size in MiB (0 unlimited)','number')+field('VerifyOutput','Require a readable video stream before import','checkbox')+field('Recreate','Recreate missing non-imported folders on scan','checkbox')+field('UnmonitorDeleted','Stop downloading files deleted from disk','checkbox'))+group('Scheduled limit',field('PeakRate','KiB/s per new yt-dlp transfer (0 disables)','number')+field('PeakStart','Start hour (0–23)','number')+field('PeakEnd','End hour (exclusive, equal hours disable)','number'))+group('Library automation',ctl('ExpiryDays','Prioritize titles expiring within this many days (0 disables priority)',String(p.ExpiryDays||0),['0','1','3','7'])+field('SaveExpiring','Save expiring episodes in Future mode within the priority window','checkbox')+field('ExpiryAlerts','Send expiry alerts through Connect','checkbox')+field('CrossService','Include extra numbered episodes from the other Play service when TVmaze IDs agree','checkbox')+field('DiscoveryAlerts','Notify when Scan finds an exact catalogue match','checkbox')+'<p>Scan checks unassigned folders and existing shows on SVT Play and TV4 Play. Review matches in Providers. Expiry priority only reorders queued downloads with confirmed dates.</p>')+group('New downloads',field('Reserve','Minimum free space in GiB','number'))
 host.innerHTML+=group('Permissions','<div class="mediaAccess">'+field('SetPermissions','Set permissions','checkbox')+ctl('FolderMode','Folder chmod',p.FolderMode||'775')+field('FileMode','File chmod')+field('MediaUser','Owner (user or UID)')+field('MediaGroup','Group (name or GID)')+'<code id="modePreview"></code><p>Leave file mode blank to derive it from folders. Blank ownership fields keep existing values. DSM must allow the change. Hard-linked files are skipped.</p></div>')
 const follow=host.querySelector('[name=followSubProfile]'),subs=host.querySelector('[name=DownloadSubtitles]')
 follow.onchange=()=>subs.disabled=follow.checked
 follow.onchange()
 namingEditors(host,p,submit)
 const mode=host.querySelector('[name=FolderMode]'),enabled=host.querySelector('[name=SetPermissions]')
 const preview=()=>{
 const file=host.querySelector('[name=FileMode]')
 for(const el of host.querySelectorAll('.mediaAccess input:not([type=checkbox])'))el.disabled=!enabled.checked
 const n=parseInt(mode.value,8)
 const format=m=>m.toString(8)+'  '+[6,3,0].map(i=>['---','--x','-w-','-wx','r--','r-x','rw-','rwx'][(m>>i)&7]).join('')
 $('modePreview').textContent=/^7[0-7]{2}$/.test(mode.value)?'Folder  '+format(n)+'\nFile    '+(file.value?(/^[67][0-7]{2}$/.test(file.value)?format(parseInt(file.value,8)):'Use 600–777 in octal'):format(n&0o666)):'Enter three octal digits starting with 7.'

 }
 mode.oninput=enabled.onchange=preview;preview()
 host.querySelector('[name=FileMode]').oninput=preview
 }else if(key==='UI'){host.innerHTML=group('This browser',desk.densityControl()+'<label>Theme<select id="theme">'+options(['Dark','Light','System'],localStorage.getItem('theme')||'Dark')+'</select></label><label>Accent<select id="accent">'+options(['Cyan','Mint','Violet'],localStorage.getItem('accent')||'Cyan')+'</select></label><p>Keyboard shortcuts · / Search · Q Queue · H Home</p>')+group('Appearance',field('Compact','Compact rows','checkbox')+field('Zone','Time zone')+ctl('DateFormat','Date format',p.DateFormat||'YYYY-MM-DD',['YYYY-MM-DD','DD/MM/YYYY','MM/DD/YYYY'])+field('TwelveHour','12-hour clock','checkbox')+field('RelativeDates','Show yesterday, today and tomorrow','checkbox'))
 for(const id of ['theme','accent'])$(id).onchange=e=>{localStorage.setItem(id,e.target.value);appearance()}
 }
 else if(key==='Tags'){submit.remove();host.innerHTML=group('Library tags',channels.filter(c=>c.Tags).map(c=>line(c.Title,esc(c.Tags))).join('')||'Edit a library item to assign tags.')}
 else{submit.remove();host.innerHTML=group('Metadata sources',line('Provider','Titles, descriptions and availability')+line('Movies','IMDb title suggestions and artwork. Add an OMDb key in Services for ratings and credits.')+line('TVmaze','TVDB folder identification, air dates, cast, directors, season posters, IMDb and TheTVDB references')+line('Refresh','Use System → Tasks to change the schedule.'))}
 if(submit.isConnected&&key!=='Profiles')desk.defaultsFor(host,{...state.Defaults,FolderMode:'775'})
 }
 }catch(e){host.textContent=e.message}
}

const libraryDefaults={View:'Posters',Sort:'Title',Filter:'All',Options:'Standard',Provider:'All',...JSON.parse(localStorage.getItem('libraryPrefs')||'{}')}
function seasonKey(v){return v.Season||v.SeasonName||0}
function downloadMeter(c,card=false){
 const all=c.Videos.length,n=tally(c),queued=c.Videos.filter(active).length
 const state=c.Videos.some(v=>v.Status==='Downloading')?['Downloading','#3bc7dc']:queued?['Queued','#b57a1d']:c.Videos.some(v=>v.Status==='Failed')?['Failed','#ba3939']:!all?['Empty','#687589']:n===all?['Complete','#38794a']:c.Videos.every(v=>v.Status==='Downloaded'||v.AirDate>new Date().toISOString().slice(0,10))?['Upcoming','#248ea7']:['Missing','#c95644']
 const pct=all?100*(n+c.Videos.reduce((a,v)=>a+(v.Status==='Downloading'?(v.Progress||0)/100:0),0))/all:0
 if(card){
  const detail=state[0]==='Downloading'&&all===1?Math.floor(pct)+'%':all?n+' / '+all:''
  return '<span class="cardProgress" style="--pct:'+Math.min(100,pct)+'%;--fill:'+state[1]+'" title="'+n+' downloaded, '+queued+' active, '+all+' total">'+state[0]+'<span>'+detail+'</span></span>'
 }
 return '<span class="meter" style="--pct:'+(all?100*n/all:0)+'%;--tone:'+state[1]+'">'+(all?n+' of '+all+' downloaded':'No videos')+(queued?' · '+queued+' active':'')+'</span>'
}
async function batchTitles(){
 const ids=[...main.querySelectorAll('.libopen')].map(b=>b.dataset.c)
 const {Pref:p}=await sys('get')
 modal.innerHTML='<h2>Edit library titles</h2><p>Choose titles from the current view. Changes apply to future downloads.</p>'+ctl('ApplyProfile','Quality profile','',['Keep current',...p.Profiles.map(x=>x.Name)])+ctl('ApplyTag','Add collection tag','')+ctl('ApplyFavorite','Favourites','',['Keep current','Favourite','Clear favourite'])+'<button id="allTitles">Select all</button><div id="titles"></div><p role="alert"></p><footer class="actions">'+button('close','Cancel')+'<button class="primary" id="batchSave">Save</button></footer>'
 const byID=new Map(channels.map(c=>[c.ID,c]))
 $('titles').innerHTML=ids.map(id=>'<label><input type="checkbox" value="'+esc(id)+'"> '+esc(byID.get(id).Title)+'</label>').join('')
 const boxes=[...$('titles').querySelectorAll('input')]
 boxes.forEach(b=>b.checked=desk.selectedTitles.has(b.value))
 $('allTitles').onclick=()=>{const on=boxes.some(b=>!b.checked);boxes.forEach(b=>b.checked=on)}
 $('batchSave').onclick=async()=>{
 const q={Op:'titles',IDs:boxes.filter(b=>b.checked).map(b=>b.value)}
 readFields(modal,q)
 if(q.ApplyProfile==='Keep current')q.ApplyProfile=''
 try{await command(q);desk.selectedTitles.clear();modal.close();await sync(true);notifySuccess('Updated '+q.IDs.length+' titles')}catch(e){modal.querySelector('[role=alert]').textContent=e.message}
 }
 showDrawer()
}
function dragQueue(){
 let from
 for(const section of main.querySelectorAll('.downloadQueue')){
 const queued=[...section.querySelectorAll('.row')].filter(row=>row.querySelector('[data-act=first]'))
 for(const row of queued){
 row.draggable=true
 row.ondragstart=e=>{from=row;e.dataTransfer.setData('text/plain',row.dataset.v)}
 row.ondragover=e=>{if(queued.includes(from))e.preventDefault()}
 row.ondrop=async e=>{
 if(!queued.includes(from)||from===row)return
 e.preventDefault()
 const order=queued.slice()
 order.splice(queued.indexOf(from),1)
 order.splice(queued.indexOf(row),0,from)
 try{await command({Op:'sort',Order:order.map(r=>[r.dataset.c,r.dataset.v])});await sync(true)}catch(err){error(err)}
 }
 }
 }
}

let libraryPrefs,libraryCategory,returnScroll=0
const scrollByCategory=new Map()
try{for(const [k,v] of JSON.parse(localStorage.getItem('playarr.positions')||'[]'))scrollByCategory.set(k,v)}catch{}
function rememberLibrary(){
 if(view!=='Library'||channel)return
 scrollByCategory.set(category,main.scrollTop)
 try{localStorage.setItem('playarr.positions',JSON.stringify([...scrollByCategory]))}catch{}
}
window.addEventListener('pagehide',rememberLibrary)
let libraryLetter=''
main.addEventListener('click',e=>{
 const letter=e.target.closest('[data-letter]')
 if(letter){libraryLetter=letter.dataset.letter==='All'?'':letter.dataset.letter;render();main.scrollTop=0}
 if(e.target.closest('[data-reset-filters]')){
 libraryPrefs.Filter=libraryPrefs.Provider='All'
 localStorage.setItem('libraryPrefs:'+category,JSON.stringify(libraryPrefs));render()
 }
})
function libraryPlaceholder(c){
 const symbol=c.Kind==='Movies'?'M3 5h18v15H3z M3 11h18 M7 5l3 6 M14 5l3 6':
  c.Kind==='TV Shows'?'M3 5h18v13H3z M8 21h8 M12 18v3':'M9 7l8 5-8 5z M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0'
 const hue=Array.from(c.Title).reduce((h,ch)=>(h*31+ch.codePointAt(0))%360,0)
 return '<span class="placeholder libraryArt" aria-hidden="true" style="--hue:'+hue+'"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linejoin="round" stroke-linecap="round"><path d="'+symbol+'"/></svg></span>'
}
main.addEventListener('error',e=>{
 if(!e.target.matches?.('.libopen>img'))return
 const c=channels.find(c=>c.ID===e.target.parentElement.dataset.c)
 if(c)e.target.outerHTML=libraryPlaceholder(c)
},true)
function libraryPage(list,empty){
 if(libraryCategory!==category){
 libraryLetter='';libraryCategory=category
 libraryPrefs={...libraryDefaults,...JSON.parse(localStorage.getItem('libraryPrefs:'+category)||'{}')}
 }
 const p=libraryPrefs,today=new Date().toLocaleDateString('sv-SE')
 const next=c=>c.Videos.map(v=>v.AirDate).filter(d=>d>=today).sort()[0]||''
 const seasons=c=>new Set(c.Videos.map(seasonKey).filter(Boolean)).size
 const ratio=c=>tally(c)/Math.max(1,c.Videos.length)
 const filters={'All':()=>true,'Recently added':c=>desk.inGroup(c,'Recently added'),'Unwatched':c=>desk.inGroup(c,'Unwatched'),'In progress':c=>desk.inGroup(c,'In progress'),'Favourites':c=>c.Favorite,'Monitored only':c=>c.Monitor,'Unmonitored only':c=>!c.Monitor,'Continuing only':c=>['Running','Continuing','Returning Series'].includes(c.Details?.Status),'Ended only':c=>c.Details?.Status==='Ended','Missing episodes':c=>c.Videos.some(v=>v.Status!=='Downloaded'&&(!v.AirDate||v.AirDate<=today)),'Expiring soon':c=>c.Videos.some(v=>v.Status==='Available'&&v.Expires>=today&&Date.parse(v.Expires)-Date.parse(today)<=604800000),'Upcoming':next,'Failed':c=>c.Videos.some(v=>v.Status==='Failed'),'Complete':c=>ratio(c)===1}
 const signatures=new Map()
 const signature=c=>{const x=c.Details?.Externals||{};return c.Kind+'-'+(x.IMDB||x.TheTVDB||c.Title.trim().toLowerCase())}
 for(const c of list){const k=signature(c);signatures.set(k,(signatures.get(k)||0)+1)}
 filters['Possible duplicates']=c=>signatures.get(signature(c))>1
 const tags=c=>(c.Tags||'').split(',').map(s=>s.trim()).filter(Boolean)
 for(const tag of new Set(list.flatMap(tags)))filters['Tag · '+tag]=c=>tags(c).includes(tag)
 if(!Object.hasOwn(filters,p.Filter))p.Filter='All'
 const last=new Map()
 const sorts={'Recently played':c=>{if(!last.has(c))last.set(c,c.Videos.reduce((m,v)=>Math.max(m,Number(localStorage.getItem(positionKey(c,v)+'.last'))||0),0));return last.get(c)},'Date added':c=>c.Added||0,'File size':c=>c.Videos.reduce((a,v)=>a+(v.Bytes||0),0),'Latest import':c=>c.Videos.reduce((a,v)=>Math.max(a,v.Finished||0),0),'Title':c=>c.Title,'Title ↓':c=>c.Title,'Provider':service,'Next airing':c=>next(c)||'9999','Seasons':seasons,'Episodes':c=>c.Videos.length,'Progress':ratio}
 if(category==='Movies'||category==='Creators'||category==='Playlists'){
 delete sorts.Seasons;delete sorts['Next airing'];delete filters['Continuing only'];delete filters['Ended only']
 if(!sorts[p.Sort])p.Sort='Title'
 if(!filters[p.Filter])p.Filter='All'
 }
 const rows=list.filter(c=>!desk.hideDone(c)&&(!libraryLetter||desk.letter(c.Title)===libraryLetter)&&filters[p.Filter](c)&&(p.Provider==='All'||service(c)===p.Provider))
 const collator=new Intl.Collator('sv',{numeric:true,sensitivity:'base'})
 rows.sort((a,b)=>{const x=sorts[p.Sort](a),y=sorts[p.Sort](b);return (typeof x==='number'?y-x:collator.compare(x,y)*(p.Sort==='Title ↓'?-1:1))||collator.compare(a.Title,b.Title)})
 const select=(key,values)=>'<label>'+key+'<select aria-label="'+key+'" data-pref="'+key+'">'+values.map(x=>'<option value="'+esc(x)+'" '+(x===p[key]?'selected':'')+'>'+esc(x==='Episodes'?'Videos':x==='Missing episodes'?'Missing':x)+'</option>').join('')+'</select></label>'
 const heading=category==='All'?'Library':category==='Creators'?'Content Creators':category
 const tabs='<div class="libraryTabs" role="group" aria-label="Library views">'+['All','TV Shows','Movies','Creators','Playlists'].map(k=>'<button data-act="category" data-kind="'+k+'" aria-pressed="'+(category===k)+'">'+k+'</button>').join('')+'</div>'
 const headingHTML='<h2>'+heading+' <small>'+rows.length+'</small></h2>'
 const choices=['TV Shows','Movies','Creators','Playlists'].map(kind=>
  '<button data-act="add" data-kind="'+kind+'">'+(kind==='Creators'?'Content Creators':kind)+'</button>').join('')
 if(!list.length)return '<div class="bar libbar">'+headingHTML+'</div>'+tabs+
  '<div class="empty startLibrary"><h1>'+(empty?'Build your library':'Add your first title')+'</h1>'+
  '<p>'+(category==='All'?'Choose what to add, then search by name or paste a link.':'Search by name or paste a link to get started.')+'</p>'+
  '<div class="actions">'+(category==='All'?choices:button('add','+ Add new','primary'))+'</div></div>'
 const add=category==='All'?'<details class="moreActions addMenu"><summary>+ Add new</summary><div>'+choices+'</div></details>':button('add','+ Add new','primary')
 const display='<details class="moreActions displayMenu"><summary>Display</summary><div>'+
  select('View',['Table','Grid','Posters','Overview','Shelves'])+select('Options',['Standard','Compact','Show folders'])+desk.posterControl()+'</div></details>'
 const manage=rows.length?'<details class="moreActions manageMenu"><summary aria-label="Library actions" title="Library actions">•••</summary><div>'+
  button('batch','Bulk edit')+button('allNames','Rename preview')+'</div></details>':''
 const bar='<div class="bar libbar">'+headingHTML+add+'<div class="libraryControls">'+
  select('Sort',Object.keys(sorts))+display+desk.filters([p.Filter,p.Provider],select('Filter',Object.keys(filters))+select('Provider',['All',...serviceNames]))+manage+'</div></div>'+tabs+
  (list.length>12||libraryLetter?desk.alphabet(list,libraryLetter):'')
 if(!rows.length)return bar+'<div class="empty"><h2>No matching titles</h2>'+button('resetLibrary','Clear filters')+'</div>'
 const table=p.View==='Table',overview=p.View==='Overview'
 const cardList=rows.map(c=>{
 const id=esc(c.ID),title=esc(c.Title)
 const creator=['Grid','Posters'].includes(p.View)&&!c.Single&&libraryKind(c)==='Creators'&&service(c)==='YouTube'
 const custom=desk.artwork(c.ID)||c.Details?.Image?.Medium
 const fallback=c.Art||c.Videos[0]?.Thumb||(!c.Videos[0]?.URL&&c.Videos.length?image(c.Videos[0]):'')
 const avatar=creator&&!custom&&c.Avatar
 const src=custom||avatar||fallback
 const artClass=creator?'creatorArt':c.Kind==='Movies'?'movieArt':''
 const backup=avatar&&fallback&&avatar!==fallback?' data-banner="'+esc(fallback)+'"':''
 const art=src?'<img class="'+artClass+'" loading="lazy" alt=""'+backup+' src="'+esc(src)+'">':libraryPlaceholder(c)
 const count=metadataIndicator(c)||downloadMeter(c,true)
 const actions='<div class="quick"><button data-act="refresh"  data-c="'+id+'" title="Refresh '+title+'">'+desk.svg('refresh')+'</button><button data-act="editItem" data-c="'+id+'" title="Edit '+title+'">'+desk.svg('edit')+'</button></div>'
 const name='<b>'+(c.Favorite?'★ ':'')+title+'</b>'+(c.Kind==='Movies'&&c.Details?.Premiered?' <small>'+esc(c.Details.Premiered.slice(0,4))+(c.Details.Rating?.Average?' · ★ '+esc(c.Details.Rating.Average):'')+'</small>':'')+(p.Options==='Show folders'?'<small>'+esc(c.Base+'/'+c.Folder)+'</small>':'')
 const open='<button class="libopen" data-act="open" data-c="'+id+'">'
 const monitor=c.Monitor?'Monitored':'Manual'
 if(table)return '<tr><td>'+open+name+'</button></td>'+[service(c),monitor,c.Profile||'Default',...(category==='All'||category==='TV Shows'?[next(c)||'—',c.Kind==='TV Shows'?seasons(c)||'—':'—']:[])].map(x=>'<td>'+esc(String(x))+'</td>').join('')+'<td>'+count+'</td><td>'+actions+'</td></tr>'
 return '<article>'+open+art+'<span class="libtext">'+name+'<small><span class="arrSource" data-source="'+esc(service(c))+'">'+esc(service(c))+'</span> · '+monitor+'</small>'+(overview?'<span>'+esc(c.Overview||'')+'</span><small>'+(c.Kind==='TV Shows'?[esc(c.Details?.Status||''),seasons(c)+' seasons'].filter(Boolean).join(' · ')+' · ':'')+esc(c.Profile||'Default')+'</small>':'')+count+'</span></button>'+desk.playLink(c)+actions+'</article>'
 })
 const cards=p.View==='Shelves'?desk.shelves(rows,cardList):desk.groupCards(rows,cardList,p.Sort.startsWith('Title'))
 return bar+'<div class="body catalogue '+p.View+(p.Options==='Compact'?' compact':'')+'">'+(table?'<table><thead><tr><th>Title</th><th>Provider</th><th>Monitor</th><th>Quality</th>'+(category==='All'||category==='TV Shows'?'<th>Next airing</th><th>Seasons</th>':'')+'<th>Downloads</th><th></th></tr></thead><tbody>'+cards+'</tbody></table>':cards)+'</div>'
}
document.addEventListener('change',ev=>{
 const k=ev.target.dataset.pref
 if(!k)return
 libraryPrefs[k]=ev.target.value
 localStorage.setItem('libraryPrefs:'+category,JSON.stringify(libraryPrefs));render()
})
async function loadToolVersions(stamp){
 const host=$('toolRows'),note=$('toolNote'),refresh=$('checkTools')
 async function load(data){
 if(!host.isConnected)return
 refresh.dataset.busy='1';refresh.disabled=true
 host.inert=true
 if(data)note.textContent=data.Update?'Updating '+data.Update+'…':'Checking versions…'
 try{
 const state=await api('tools',data)
 if(!host.isConnected)return
 note.textContent=state.Busy?'Checking downloaders…':state.Tools?.length?'':'No tool versions yet. Select Check for updates.'
 host.innerHTML=(state.Tools||[]).map(t=>group(t.Name,line('Installed',esc(t.Installed||'Unavailable'))+line('Latest release',esc(t.Latest||'Unknown'))+line('Executable',esc(t.Path||'Missing'))+line('Update location',esc(t.Target))+line('Last checked',esc(stamp(t.Checked)))+(t.Error?'<p class="danger">'+esc(t.Error)+'</p>':'')+(t.Pinned?'<small>Automatic updates paused. Update to resume.</small>':'')+(t.Previous?'<button data-restore-tool="'+esc(t.Name)+'" '+(state.Busy?'disabled':'')+'>Restore previous version</button>':'')+'<button data-update="'+esc(t.Name)+'" '+(state.Busy?'disabled':'')+'>Update '+esc(t.Name)+'</button>')).join('')
 if(state.Busy)setTimeout(()=>load(),1200)
 else {delete refresh.dataset.busy;refresh.disabled=!!refresh.dataset.checking}
 }catch(e){note.textContent=e.message;delete refresh.dataset.busy;refresh.disabled=!!refresh.dataset.checking}
 finally{host.inert=false}
 }
 refresh.onclick=()=>load({})
 host.onclick=async e=>{
 const {update,restoreTool}=e.target.dataset
 if(update)load({Update:update})
 if(restoreTool&&await ask('Restore the previous '+restoreTool+' version and pause automatic updates until the next manual update?'))load({Update:'restore:'+restoreTool})
 }
 await load()
}

function updateJobTotals(pairs){
 desk.jobs(pairs.filter(([,v])=>active(v)).map(([,v])=>({speed:v.Hold||v.Status!=='Downloading'?0:v.Transfer?.Speed||0,done:v.Transfer?.Received||0,size:v.Transfer?.Total||0})))
}
function render(){
 desk.transition()
 const pairs=channels.flatMap(c=>c.Videos.map(v=>[c,v]))
 const pages={Queue:v=>active(v),Completed:v=>v.Status==='Downloaded',Failed:v=>v.Status==='Failed'}
 updateJobTotals(pairs)
 navigation(pairs)
 if(['settings','links','Transcoding','access'].includes(view)||configPages.includes(view)||systemPages.includes(view))return
 if(mediaPages.includes(view)){collection(pairs);return}
 if(view==='Import'||view==='Add'||view==='Discover')return
 if(view==='Settings'){if(!$('findSetting'))main.innerHTML=settingsPage();return}
 if(view==='Direct'){
 if($('direct')){ $('singles').innerHTML=singleDownloads();return }
 main.innerHTML=directPage();bindDirect();return
 }
 let c=channels.find(c=>c.ID===channel)
 let body=''
 if(c){
 const videos=desk.sorted(c.ID,c.Videos)

 const kind=isYouTubePlaylist(c)?'YouTube playlist':c.Kind==='Creators'||!c.Kind?'Content Creators':c.Kind
 const art=desk.artwork(c.ID)||c.Art||image(c.Videos[0])
 const backdrop=art?'linear-gradient(90deg,#0b1017f5,#0b1017ce 48%,#0b101785),url('+esc(art)+')':'linear-gradient(115deg,#101c2a 25%,#16374a)'
 const manage='<button data-cover-id="'+esc(c.ID)+'">Artwork</button>'+button('rename','Rename preview')+button('scan','Scan disk')
 const monitor=button('monitor',c.Monitor?'Monitoring · '+esc(c.Mode||'Future'):'Set up monitoring')
 body=`<div class="bar titleBar">
   ${button('Library','‹ Library')}<span class="crumb">${esc(kind)} / ${esc(c.Title)}</span>
   <div class="actions">${button('editItem','Edit')}${monitor}<button data-act="scan" title="Check local files without refreshing metadata">Scan files</button><button data-act="refresh" aria-label="Refresh and scan" title="Refresh and scan">${desk.svg('refresh')} <span>Refresh &amp; scan</span></button>
    <details class="moreActions"><summary aria-label="Manage title">•••</summary><div>${manage}</div></details>
   </div>
  </div>
  <div class="hero titleHero" style="background-image:${backdrop}">
   ${cover(c)?'<img class="cover" alt="" src="'+esc(cover(c))+'">':''}
   <small>${esc(service(c))} · ${esc(kind)}</small>
   <h1>${esc(c.Title)}</h1>${metadataSlot(c)}
   ${c.Kind==='Movies'?movieHeader(c):''}
   <div class="titleActions">${desk.playLink(c,true)}
    ${downloadMeter(c)}
   </div>
   <details open class="titleFolder"><summary>Library folder</summary>
    <div class="itemPath"><span>${esc(c.Base+'/'+c.Folder)}</span></div>
   </details>
   ${externalLinks(c)}
  </div>
  <div class="body titleBody">${desk.details(c.ID,videos,c.Kind==='Movies'?'Media':c.Kind==='TV Shows'?'Episodes':'Videos',()=>episodeList(c,videos))}</div>`
 }else if(view==='Library'){
 const library=channels.filter(c=>!c.Single)
 const filtered=library.filter(c=>(category==='All'||libraryKind(c)===category))
 body=libraryPage(filtered,!library.length)
 }else{
 const list=pairs.filter(([c,v])=>pages[view](v))
 body='<div class="bar"><h2>'+view+'</h2>'+relatedPages()+'</div><div class="body">'+(view==='Queue'||view==='Failed'?'<div class="hubQueue">'+(view==='Queue'?'<button data-queue-clock>Pause new downloads until…</button>'+(list.some(([,v])=>!v.Hold)?button('pauseJobs','Pause all'):'')+(list.some(([,v])=>v.Hold||v.Status==='Paused')?button('resumeJobs','Resume all'):''):'')+(pairs.some(([,v])=>v.Status==='Failed')?'<button data-retry-failed>Retry all failed</button>':'')+'</div>':'')+(view==='Queue'&&list.length?'<div data-total-rate>'+desk.total()+'</div>':'')+(list.length?view==='Completed'||view==='Failed'?activityTable(list):downloadQueues(list):'<div class="empty">'+($('search').value?'No matching videos':view==='Queue'?'Queue is empty':view==='Failed'?'No failed downloads':'No completed downloads yet')+'<p>'+button('Library','Browse library')+'</p></div>')+'</div>'
 }
 const showPath=main.querySelector('.titleFolder[open]')&&main.querySelector('[data-item-view]')?.dataset.itemView===channel
 const prior=$('mediaQuery')
 const selection=prior&&document.activeElement===prior?[prior.selectionStart,prior.selectionEnd]:null
 main.innerHTML=body
 if(showPath&&c)main.querySelector('.titleFolder').open=true
 if(view==='Library'&&!c)desk.showSelection()
 if(view==='Queue')for(const row of $('main').querySelectorAll('.row[data-v]')){
  const link=document.createElement('button')
  link.type='button';link.className='arrTraceLink';link.textContent='Details ›'
  link.onclick=e=>{e.stopPropagation();arrUI.jobProgress(false,row.dataset.c,row.dataset.v)}
  row.querySelector('.grow')?.append(link)
  row.addEventListener('click',e=>{
   if(!e.target.closest('button,a,input,select,details,label,[data-action]')&&!window.getSelection()?.toString()){e.stopPropagation();link.click()}
  })
 }
 if(view==='Queue'){dragQueue();arrUI.conversions(main.querySelector('.body'),false,true)}
 if(c)bindMediaSearch(c,prior,selection)
}
let syncRequest=0
const liveVideos=new Map()
const jobKey=(c,v)=>JSON.stringify([c,v])
async function sync(force=false){
 const request=++syncRequest
 const data=await api('library?since='+encodeURIComponent(force?'':previous))
 if(request!==syncRequest)return
 const snapshot=JSON.stringify(data.Blocked||[])
 const conversionChanged=snapshot!==blockedSnapshot
 if(conversionChanged){
  blockedSnapshot=snapshot
  blockedConversions=new Map((data.Blocked||[]).map(j=>[jobKey(j.Channel,j.ID),j]))
 }
 const warning=$('saveWarning')
 warning.hidden=!data.Warning
 warning.textContent=data.Warning
 if(data.Library){
  channels=data.Library
  sharedRoots=new Set(data.SyncRoots||[])
  liveVideos.clear()
  for(const c of channels){
   c.Videos??=[]
   const wanted=new Set(data.Wanted?.[c.ID]||[])
   for(const v of c.Videos){v.Wanted=wanted.has(v.ID);cacheWatch(c,v)}
   for(const v of c.Videos)if(active(v))liveVideos.set(jobKey(c.ID,v.ID),[c,v])
  }
 }
 const changed=new Set(),changedTitles=new Set()
 for(const job of data.Jobs){
  const key=jobKey(job.Channel,job.ID),pair=liveVideos.get(key)
  if(!pair)continue
  const v=pair[1]
  if(v.DownloadQuality!==job.DownloadQuality||v.Progress!==job.Progress||v.Stage!==job.Stage||v.Waiting!==job.Waiting||JSON.stringify(v.Transfer)!==JSON.stringify(job.Transfer))changed.add(key)
  Object.assign(v,{DownloadQuality:job.DownloadQuality,Progress:job.Progress,Stage:job.Stage,Waiting:job.Waiting,Transfer:job.Transfer})
 }
 if(data.Library){render();previous=data.Version;return}
 if(conversionChanged&&view==="History"){render();return}
 if(!changed.size)return
 for(const key of changed)changedTitles.add(liveVideos.get(key)[0])
 for(const c of changedTitles){
  for(const meter of main.querySelectorAll('.libopen[data-c="'+CSS.escape(c.ID)+'"] .cardProgress'))meter.outerHTML=downloadMeter(c,true)
 }
 const pairs=[...liveVideos.values()]
 updateJobTotals(pairs)
 for(const label of main.querySelectorAll('[data-queue-source]')){
  const name=label.dataset.queueSource
  label.textContent=queueSummary(name,pairs.filter(([c,v])=>service(v.URL?{Source:v.URL}:c)===name))
 }
 for(const el of main.querySelectorAll('.row[data-c][data-v]')){
  const key=jobKey(el.dataset.c,el.dataset.v)
  if(!changed.has(key))continue
  const temp=document.createElement('template')
  temp.innerHTML=row(...liveVideos.get(key))
  for(const selector of ['.grow>small','.state','.jobControls']){
   const next=temp.content.querySelector(selector),current=el.querySelector(selector)
   if(next&&current&&!current.querySelector('.arrMenu:popover-open')&&!current.isEqualNode(next))current.replaceWith(next)
  }
 }
}
const rootsUI={TV:'TV Shows',SVTMovies:'Movies',YouTube:'Content Creators'}
function service(c){
 const host=(c.Source||'').trim().toLowerCase().split('/')[2]?.replace(/^www[.]/,'')
 return sourceByHost[host]||'YouTube'
}
function destination(c){
 return storage[c.Kind==='Movies'?'SVTMovies':c.Kind==='TV Shows'?'TV':'YouTube']||storage.Media
}
const kindPicker='<label>Destination for Nordic videos<select id="kind"><option>TV Shows</option><option>Movies</option></select></label>'
const settingGroups=[
 ['Application',['General','UI','access']],
 ['Media library',['Downloads','Metadata','Tags']],
 ['Quality & encoding',['Profiles','Transcoding']],
 ['Integrations',['Providers','links']],
 ['System',systemPages]
]
const groupIcons={
 Application:'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
 'Media library':'M2 6h8l2 2h10v12H2z',
 'Quality & encoding':'M4 20v-6m0-4V4m8 16V9m0-4V4m8 16v-3m0-4V4M2 10h4v4H2zM10 5h4v4h-4zM18 13h4v4h-4z',
 Downloads:'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',
 Integrations:'M9 15l6-6M7 11l-2 2a4 4 0 0 0 6 6l2-2M11 7l2-2a4 4 0 0 1 6 6l-2 2',
 System:'M3 4h18v16H3zM3 10h18M6 7h1M7 15h3m4 0h3'
}
function sidebarIcon(path){
 return '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="'+path+'"/></svg>'
}
const systemIcons={'Status': 'M4 4h16v13H4zM2 20h20', 'Recycle Bin': 'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7', 'Tasks': 'M3 6l2 2 4-5M12 6h9M3 15l2 2 4-5M12 15h9', 'Backups': 'M3 4h18v5H3zM5 9v12h14V9M9 13h6', 'Updates': 'M12 2v12m-5-5 5 5 5-5M3 15v5h18v-5', 'Events': 'M2 12h5l3-9 4 18 3-9h5', 'Logs': 'M5 3h14v18H5zM8 8h8M8 12h8M8 16h5'}
const settingCards=[
 ...systemPages.map((key,i)=>[key,key,['Health, storage and diagnostics','Recover deleted files','Scheduled jobs and maintenance','Database backups and recovery','Versions and release channels','Recent system activity','Application log messages'][i],systemIcons[key]]),
 ['Downloads','Media Management','Root folders, imports, naming and permissions','M3 13l3-9h12l3 9v7H3z M3 13h18M6 17h1m3 0h1'],
 ['Profiles','Quality','Default quality, video resolution and audio options','M3 5h18v14H3zM7 10v4m3-4v4m-3-2h3M14 10h1a2 2 0 0 1 0 4h-1z'],
 ['Providers','Services','Enable services, manage credentials and choose default profiles','M4 4a16 16 0 0 1 16 16M4 10a10 10 0 0 1 10 10M5 18a1 1 0 1 0 0 2 1 1 0 1 0 0-2'],

 ['Transcoding','Remote Transcoding','Remote transcoder connections and priorities','M3 4h18v6H3z M3 14h18v6H3z M6 7h3 M6 17h3'],
 ['links','Connections','Notifications and media servers','M8 7q-5 5 0 10M16 7q5 5 0 10M5 4q-8 8 0 16M19 4q8 8 0 16M12 10a2 2 0 1 0 0 4 2 2 0 1 0 0-4'],
 ['Metadata','Metadata','Episode guides, artwork and show details','M9 9h12v12H9zM6 15H3V3h12v3'],
 ['Tags','Tags','Labels assigned to library items','M3 3h9l9 9-9 9-9-9zM8 7v2'],
 ['General','General','Host, logging and automatic backups','M3 6h5m4 0h9M3 12h11m4 0h3M3 18h5m4 0h9M8 4h4v4H8zM14 10h4v4h-4zM8 16h4v4H8z'],
 ['access','Security','Sign-in requirements and automation key','M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3'],
 ['UI','Appearance','Theme, calendar dates, time zone and row density','M2 12Q12-4 22 12 12 28 2 12M15 12a3 3 0 1 0-6 0 3 3 0 1 0 6 0']
]
function namingEditors(host,p,submit){
 const common=['quality','codec','source','service']
 const tv=['show','year','code','season:00','episode:00','title','date','tvdb','imdb','tmdb',...common]
 const config={
  TV:['SeriesDirectory','TV Shows',[
   ['Template','Episode filename','{show} ({year}) - s{season:00}e{episode:00} ({quality}-{source}) (tvdb-{tvdb})',tv],
   ['DailyTemplate','Daily filename','{show} - {date} ({code}) (tvdb-{tvdb})',tv],
   ['DocumentaryTemplate','Documentary filename','{show} - {code} - {title} ({quality}) (tvdb-{tvdb})',tv]]],
  SVTMovies:['MovieDirectory','Movies',[['MovieTemplate','Movie filename','{movie}.{year}.{quality}.{imdb}-{source}',['movie','year','imdb','tvdb','tmdb',...common]]]],
  YouTube:['CreatorDirectory','Creators',[['CreatorTemplate','Video filename','{date} - {title}',['creator','date','title',...common]]]]
 }
 for(const [key,title] of Object.entries({...rootsUI,Temp:'Temporary downloads'})){
  const row=host.querySelector('[data-media="'+key+'"]'),input=row.querySelector('input')
  row.querySelector('[data-browse]').onclick=()=>chooseFolder(input)
  if(key==='Temp')continue
  const [directory,kind,formats]=config[key]
  const sample=async values=>{
   const full={...p,...values}
   const paths=await sys('namingPaths',{Name:kind,Pref:full})
   return paths.map((path,i)=>(i?['','Daily · ','Documentary · '][i]:'')+input.value.trim().replace(/\/+$/,'')+'/'+path).join('\n')
  }
  let revision=0
  async function refresh(){
   const n=++revision,code=row.querySelector('code')
   try{const result=await sample({});if(revision===n)code.textContent=result.split('\n')[0]}catch(e){if(revision===n)code.textContent=e.message}
  }
  refresh()
  input.onchange=refresh
  row.querySelector('[data-import]').onclick=()=>{
   if(!submit.disabled)return error(new Error('Save or cancel your changes before importing.'))
   importPage(title,input.value.trim()).catch(error)
  }
  row.querySelector('[data-names]').onclick=()=>{
   const fields=[{key:directory,label:'Folder name',value:p[directory],tokens:['title','year','tvdb','imdb','tmdb'],optional:true,limit:150,help:'Include {title} or leave blank for the built-in folder name.'}]
   if(key==='TV')fields.push({key:'Seasons',label:'Create season folders',value:p.Seasons})
   for(const [name,label,preset,tokens] of formats){
    const inherit=name==='DailyTemplate'||name==='DocumentaryTemplate'
    fields.push({key:name,label,preset,tokens,optional:inherit,value:inherit?p[name]:p[name]&&p[name]!=='{dotted}'?p[name]:preset,
     withTitle:name==='Template'?'{show} - {code} - {title} ({quality}-{source}) (tvdb-{tvdb})':'',
     help:inherit?'Leave blank to use the episode filename. Reset inserts a style preset.':key==='YouTube'?'The provider ID is added automatically.':name==='Template'?'Keep an episode code for disk scans.':''})
   }
   editMediaNames(title,fields,async values=>{
    const folder=values[directory]
    if(folder&&(!folder.includes('{title}')||new TextEncoder().encode(folder).length>150))throw Error('Include {title} and keep the folder format within 150 bytes.')
    return sample(values)
   },values=>{Object.assign(p,values);submit.disabled=false;refresh()})
  }
 }
}
function mediaFolders(){
 return '<p>Choose one root per media type. Changing a library root removes its entries and queued downloads. Files stay in place. Import titles from the new root manually.</p>'+Object.entries({...rootsUI,Temp:'Temporary downloads'}).map(([key,title])=>group(title,
  '<div class="mediaRoot" data-media="'+key+'"><div class="rootLine"><input aria-label="'+title+' folder" required pattern="/.*" data-root="'+key+'" value="'+esc(storage[key]||storage.Media||'')+'"><button type="button" data-browse>Browse…</button>'+
  (key==='Temp'?'':'<button type="button" data-import>Import</button><button type="button" data-names>Edit naming</button>')+'</div>'+(key==='Temp'?'':'<code></code>')+'</div>')).join('')
}

main.addEventListener('input',e=>{
 if(e.target.id!=='findSetting')return
 const q=e.target.value.trim().toLowerCase()
 for(const card of main.querySelectorAll('.settingsList button[data-act]')){
 const [id,title,desc]=settingCards.find(x=>x[0]===card.dataset.act)
 const group=settingGroups.find(([,keys])=>keys.includes(id))[0]
 const aliases={Providers:serviceNames.join(' ')+' schedule limits',access:'password login security',UI:'dark light color colour',Downloads:'paths directories root folders import rename disk storage advanced season folder filename quality',General:'advanced backup interval schedule',Profiles:'advanced resolution bitrate upgrade',links:'plex jellyfin sync playback watched progress'}
 const text=[id,title,desc,group,aliases[id]].join(' ').toLowerCase()
 card.hidden=!q.split(/\s+/).every(term=>text.includes(term))
 const name=card.querySelector('b'),icon=name.querySelector('svg')
 name.textContent=title;desk.highlight(name,q);name.prepend(icon)
 const detail=card.querySelector('small');detail.textContent=desc;desk.highlight(detail,q)
 }
 const count=main.querySelectorAll('.settingsList button:not([hidden])').length
 $('settingCount').textContent=q?(count?count+(count===1?' matching setting':' matching settings'):'No matches. Try a service name, folder or theme.'):''
 $('settingCount').hidden=!q
})
function settingsPage(){
 return '<div class="bar"><h2>Settings</h2><input id="findSetting" type="search" aria-label="Search settings" placeholder="Search settings"><div class="actions"><button data-guide>Setup guide</button>'+advancedButton()+'</div></div><div class="body settingsList"><p id="settingCount" role="status" hidden></p>'+settingGroups.map(([heading,ids])=>'<section class="settingCluster"><h3>'+heading+'</h3>'+ids.map(key=>settingCards.find(c=>c[0]===key)).map(([id,title,desc,path])=>button(id,`<b><svg aria-hidden="true" viewBox="0 0 24 24"><path d="${path}"/></svg>${title}</b><small>${desc}</small>`)).join('')+'</section>').join('')+'</div>'
}
function advancedButton(){return button('advanced',advanced?'Hide advanced':'Show advanced')}
function displayDate(s){
 if(!/^\d{4}-\d{2}-\d{2}$/.test(s))return s
 const [y,m,d]=s.split('-')
 if(relativeDates){
 const today=new Date().toLocaleDateString('sv-SE',{timeZone:zone})
 const offset=(Date.parse(s)-Date.parse(today))/86400000
 if(Math.abs(offset)<=1)return ['Yesterday','Today','Tomorrow'][offset+1]
 }
 return dateFormat==='DD/MM/YYYY'?d+'/'+m+'/'+y:dateFormat==='MM/DD/YYYY'?m+'/'+d+'/'+y:s
}
function displayTime(date){
 return displayDate(date.toLocaleDateString('sv-SE',{timeZone:zone}))+' '+date.toLocaleTimeString(twelveHour?'en-US':'sv-SE',{timeZone:zone,hour12:twelveHour})
}
function settingHost(section,title){
 channel='';view=section;render();main.scrollTop=0
 main.innerHTML='<div class="bar"><h2>Settings · '+title+'</h2>'+button('Settings','All settings')+'</div><div class="body workspace"><div class="panel controls" id="settingsForm"></div></div>'
 return $('settingsForm')
}
function singleDownloads(){
 const singles=channels.filter(c=>c.Single&&c.Videos.length)
 return singles.length?'<h3>Individual downloads</h3>'+singles.map(c=>row(c,c.Videos[0])).join(''):''
}
function directPage(){
 return `<div class="bar"><h2>Custom Download</h2>${relatedPages()}</div>
 <div class="body workspace directWorkspace">
  <form id="direct" class="panel">
   <h2>Download one video</h2>
   <p class="muted">Save a single video without following the series or creator.</p>
   <label>Video URL<input id="one" type="url" autocomplete="off" placeholder="https://…" required aria-describedby="supportedLinks"></label>
   <small id="supportedLinks">Supported links · ${serviceNames.map(esc).join(', ')}</small>
   <div class="directOptions">
    <label>Quality<select id="singleProfile"><option value="">Provider default</option></select></label>
    ${kindPicker}
   </div>
   <p class="danger" role="alert"></p>
   <button class="primary">Queue download</button>
  </form>
  <section id="singles">${singleDownloads()}</section>
 </div>`
}
function bindDirect(){
 const f=$('direct'),select=$('singleProfile')
 api('profile-list').then(names=>names.forEach(x=>select.add(new Option(x,x)))).catch(error)
 f.onsubmit=async ev=>{
 ev.preventDefault()
 const b=f.querySelector('button');b.disabled=true;b.textContent='Checking link…'
 try{await api('single',{Profile:select.value,URL:$('one').value,Kind:$('kind').value});$('one').value='';await sync(true)}
 catch(e){f.querySelector('.danger').textContent=e.message}
 finally{b.disabled=false;b.textContent='Queue download'}
 }
}
function movieHeader(c){
 const v=c.Videos[0]||{}
 const facts=[['Status',displayStatus(v)],['Quality profile',c.Profile||'Default'],['Size',v.Bytes?bytes(v.Bytes):''],['Runtime',!c.Details?.Runtime&&v.Duration?Math.round(v.Duration/60)+' min':''],['Expires',v.Expires]]
 return showFacts(c,false)+'<div class="movieFacts">'+facts.filter(([,x])=>x).map(([k,x])=>'<div><small>'+k+'</small><br>'+esc(x)+'</div>').join('')+'</div><p>'+esc(c.Overview||v.Summary||'')+'</p>'
}
function showFacts(c,includeSource=true){
 const d=c.Details
 const seasons=new Set((c.Videos||[]).map(v=>v.Season).filter(Boolean)).size
 const tags=[includeSource&&service(c),c.Videos?.length&&c.Videos.every(v=>v.StreamOnly)?'Streaming only':c.Videos?.some(v=>v.StreamOnly)?'Some episodes streaming only':'',d?.Certification,d?.Runtime,d?.Premiered?.slice(0,4),d?.Status,d?.Network?.Name,d?.Language,...(d?.Genres||[]),c.Kind==='TV Shows'&&seasons?seasons+' season'+(seasons===1?'':'s'):'',d?.Rating?.Average?(c.Kind==='Movies'?'IMDb ★ ':'TVmaze ★ ')+d.Rating.Average+'/10':'']
 const ids=d?.Externals
 const imdb=/^tt[0-9]+$/.test(ids?.IMDB)?'<a href="https://www.imdb.com/title/'+ids.IMDB+'/" target="_blank" rel="noopener">IMDb '+ids.IMDB+'</a>':''
 const tvdb=ids?.TheTVDB>0?'<a href="https://thetvdb.com/dereferrer/series/'+Number(ids.TheTVDB)+'" target="_blank" rel="noopener">TheTVDB '+Number(ids.TheTVDB)+'</a>':''
 return '<div class="facts">'+tags.filter(Boolean).map(t=>'<span>'+esc(t)+'</span>').join('')+imdb+tvdb+'</div>'+[
 ['Original title',d?.Name!==c.Title?d?.Name:''],['Cast',d?.Cast?.join(', ')],['Directors',d?.Directors?.join(', ')]
 ].filter(([,v])=>v).map(([k,v])=>'<p class="muted"><b>'+k+'</b> · '+esc(v)+'</p>').join('')
}
function normalizeDiscoveryLink(q){
  if(/^(?:(?:www|m)\.)?(?:youtube\.com|youtu\.be|svtplay\.se|tv4play\.se|tv[.]nrk[.]no|dr[.]dk|areena[.]yle[.]fi|(?:player[.])?vimeo[.]com|(?:clips[.])?twitch[.]tv)\//i.test(q))q='https://'+q
  q=q.replace(/^https?:\/\//i,'https://')
 return q
}
function discoveryKey(raw){
 if(!raw)return ''
 try{
  const u=new URL(raw)
  const host=u.hostname.replace(/^(www|m)\./,'')
  const path=u.pathname.replace(/\/+$/,'')
  if(host==='youtu.be')return 'video:'+path.slice(1)
  if(host==='youtube.com'){
   if(u.searchParams.get('list'))return 'playlist:'+u.searchParams.get('list')
   if(path.startsWith('/@'))return 'handle:'+path.split('/')[1].toLowerCase()
   if(path.startsWith('/channel/'))return 'channel:'+path.split('/')[2]
   if(path==='/watch'&&u.searchParams.has('v'))return 'video:'+u.searchParams.get('v')
   if(/^\/(shorts|live)\//.test(path))return 'video:'+path.split('/')[2]
  }
  return host+path+(['svtplay.se','tv4play.se','tv.nrk.no'].includes(host)?'':u.search)
 }catch{return raw}
}
function combinedDiscovery(form,openPanel,closePanel,busy,playlistLink=''){
 main.querySelector('h2').textContent='Discover'
 form.classList.add('combined')
 form.innerHTML=`
  <div class="searchLine"><input id="url" type="search" aria-label="Title, creator or link" placeholder="Title, creator or link" autocomplete="off" aria-describedby="urlHelp"><button class="primary">Search</button></div>
  <small id="urlHelp" class="muted">Search shows, movies and creators together, or paste a playlist link or YouTube @handle.</small>
  <details><summary></summary><div class="discoveryOptions">
   <label>Source<select id="discoverSource"><option value="">All sources</option></select></label>
   <label>Media type<select id="discoverType"><option value="">All media</option><option>TV Shows</option><option>Movies</option><option value="Creators">Content creators</option><option value="Playlists">YouTube playlists</option></select></label>
   <label><input id="discoverVideo" type="checkbox"> Include individual YouTube videos</label>
  </div></details>
  <div class="recentTerms"></div><div role="status" class="discoverProgress"></div><div class="shelves"></div>`
 const input=$('url'),source=$('discoverSource'),type=$('discoverType'),videos=$('discoverVideo')
 const recent=form.querySelector('.recentTerms'),status=form.querySelector('[role=status]'),rows=form.querySelector('.shelves')
 const enabled=serviceNames.filter(n=>!linkOnly(n)&&!disabledSources[n]&&!sourceRules[n]?.NoSearch)
 enabled.forEach(n=>source.add(new Option(n,n)))
 const key='playarr.discoveryTerms'
 let terms=[],controller,observer
 try{terms=JSON.parse(localStorage.getItem(key)).filter(t=>typeof t==='string').slice(0,5)}catch{}
 function historyButtons(){
  recent.replaceChildren()
  const choices=document.createElement('datalist')
  choices.id='discoverSuggestions';input.setAttribute('list',choices.id)
  for(const term of new Set(terms))choices.append(new Option(term,term))
  recent.append(choices)
  if(!terms.length)return
  for(const term of [...terms,null]){
   const b=recent.appendChild(document.createElement('button'))
   if(term){
    const remove=recent.appendChild(document.createElement('button'))
    remove.type='button';remove.textContent='×';remove.setAttribute('aria-label','Forget '+term)
    remove.onclick=()=>{terms=terms.filter(t=>t!==term);localStorage.setItem(key,JSON.stringify(terms));historyButtons()}
   }
   b.type='button';b.textContent=term??'Clear recent searches'
   b.onclick=()=>{
    if(term){input.value=term;run(true)}
    else{terms=[];try{localStorage.removeItem(key)}catch{}historyButtons()}
   }
  }
 }
 const cleanup=new MutationObserver(()=>{
  if(!form.isConnected){controller?.abort();observer?.disconnect();cleanup.disconnect()}
 })
 cleanup.observe(main,{childList:true})
 function run(submit=false){
  if(busy())return
  const filter=type.value,provider=source.value
  videos.disabled=!!(provider&&provider!=='YouTube'||filter&&filter!=='Movies')
  const individual=videos.checked&&!videos.disabled
  form.querySelector('summary').textContent=[provider||'All sources',type.selectedOptions[0].text,individual?'YouTube videos':''].filter(Boolean).join(' · ')
  let q=normalizeDiscoveryLink(input.value.trim())
  if(submit&&terms.includes(q))sessionStorage.setItem('playarr.lastQuery',q)
  const direct=/^(https:\/\/|@|UC[\w-]{22}$)/i.test(q)
  if(q&&!direct&&(q.length<2||q.length>150)){status.textContent='Enter 2–150 characters.';return}
  closePanel();controller?.abort();observer?.disconnect()
  controller=new AbortController()
  const {signal}=controller
  rows.replaceChildren();status.textContent='';status.classList.remove('fetching')
  if(direct){
   const name=service({Source:q})
   if(disabledSources[name]){status.textContent=name+' is disabled in Settings → Services.';return}
   if(name==='YouTube'&&q.startsWith('https://')&&!/^https:\/\/(?:(?:www|m|music)[.])?(?:youtube[.]com|youtu[.]be)\//i.test(q)){
    status.textContent='Use a supported provider link.';return
   }
   const creator=['YouTube','Twitch','Vimeo'].includes(name)
   const movie=name==='YouTube'&&(individual||filter==='Movies')&&/(youtu\.be\/|\/watch\?|\/shorts\/)/i.test(q)
   const kind=filter==='Playlists'?'Playlists':creator?(movie?'Movies':'Creators'):filter==='Movies'||!filter&&q.includes('svtplay.se/video/')?'Movies':'TV Shows'
   openPanel(input,{URL:q},kind,()=>api('preview',{URL:q,Kind:kind},signal))
   return
  }
  if(q&&submit){
   terms=[q,...terms.filter(t=>t!==q)].slice(0,5)
   try{localStorage.setItem(key,JSON.stringify(terms))}catch{}
   sessionStorage.setItem("playarr.lastQuery",q)
   historyButtons()
  }
  const jobs=[
   ['SVT Play','TV Shows','TV shows'],['NRK TV','TV Shows','TV shows'],
   ['SVT Play','Movies','Movies'],['YouTube','Creators','Content creators'],['YouTube','Playlists','YouTube playlists'],
   ['TV4 Play',filter==='Movies'?'Movies':'TV Shows',filter||'TV4 Play · Shows and movies'],
   ...(individual?[['YouTube','Movies','YouTube videos']]:[])
  ].filter(([name,kind])=>enabled.includes(name)&&(!provider||provider===name)&&(!filter||filter===kind))
  if(!jobs.length){status.textContent='No searchable sources for this selection. Change filters or paste a link.';return}
  const topics=['Retro computing','Space exploration','Documentary','Photography','Food and travel','History','Wildlife','Engineering','Music','Comedy','Science','Gaming','Sports','Technology','True crime','Design']
  const interests=q?[]:arrUI.interests(rows,'playarr',topics,()=>run())
  const targets=jobs.filter(([name])=>name==='YouTube')
  const personal=interests.map((topic,i)=>[...(targets.length?targets:jobs)[i%(targets.length||jobs.length)],topic])
  const saved=new Set(),ids=new Set()
  for(const c of channels){
   if(c.Single)continue
   if(c.Source)saved.add(discoveryKey(c.Source))
   if(c.ID){ids.add(c.ID);saved.add('channel:'+c.ID)}
  }
  let excluded=false
  const failed=new Set(),queue=[]
  const favorites=new Map()
  if(!q)for(const c of channels){
   if(c.Single)continue
   const name=service(c)
   favorites.set(name,(favorites.get(name)||0)+1)
  }
  const favorite=[...favorites].sort((a,b)=>b[1]-a[1])[0]?.[0]
  let picks
  if(favorite&&jobs.some(([name])=>name===favorite)){
   const shelf=rows.appendChild(document.createElement('section'))
   shelf.hidden=true
   shelf.innerHTML='<div class="shelfTitle"><h3>More from '+esc(favorite)+'</h3></div><div class="discoveryTrack"></div>'
   picks=shelf.lastChild;arrUI.shelf(picks,'More from '+favorite)
  }
  rows.insertAdjacentHTML('afterbegin',arrUI.loading())
  const displayed=new Set()
  let pending=jobs.length+personal.length,active=0
  function report(){
   if(signal.aborted)return
   status.classList.toggle('fetching',pending>0)
   if(!pending||rows.querySelector('.discoveryCard'))rows.querySelector('.arrLoading')?.remove()
   status.textContent=[pending?(q?'Searching…':'Loading picks…'):!rows.querySelector('.discoveryCard')?(excluded?'No new titles found. Matches are already in your library.':'No titles found.'):'',failed.size?'Unavailable: '+[...failed].join(', '):''].filter(Boolean).join(' ')
  }
  function pump(){
   while(!signal.aborted&&active<2&&queue.length){
    const card=queue.shift()
    if(!card.isConnected)continue
    active++
    card.preview().catch(()=>{}).finally(()=>{active--;pump()})
   }
  }
  observer=new IntersectionObserver(entries=>{
   for(const e of entries)if(e.isIntersecting&&!signal.aborted){observer.unobserve(e.target);queue.push(e.target)}
   pump()
  })
  function addCard(track,hit,name,kind,rank){
   const card=document.createElement('button')
   card.className='discoveryCard';card.type='button';card.style.order=rank
   function paint(c){
    const title=c?.Title||hit.Title||name
    const src=c?.Details?.Image?.Medium||c?.Art||c?.Avatar||hit.Art||image(c?.Videos?.[0])
    card.innerHTML='<span class="cover">'+libraryPlaceholder({Title:title,Kind:kind})+'</span><strong>'+esc(title)+'</strong><small>'+esc(name)+'</small>'
    card.title=title
    if(src){
     const img=document.createElement('img');img.alt='';img.loading='lazy';img.onerror=()=>img.remove();img.src=src
     card.firstChild.append(img)
     if(!q&&!rank&&!signal.aborted&&(!personal.length||track===rows.querySelector('section .discoveryTrack'))&&!rows.querySelector('.arrFeature')){
      arrUI.feature(rows,card,title,name,src)
      card.feature=rows.querySelector('.arrFeature')
      const bar=rows.querySelector('.interestBar');if(bar)rows.prepend(bar)
     }
    }
   }
   let promise
   card.preview=()=>promise??=api('preview',{URL:hit.URL,Kind:kind},signal).then(c=>{
    if(!signal.aborted){
     const owned=ids.has(c.ID)||saved.has(discoveryKey(c.Source))
     if(owned)excluded=true
     if(owned||filter&&libraryKind(c)!==filter){
      card.feature?.remove();card.remove()
      track.parentElement.hidden=!track.childElementCount&&!track.previousElementSibling.querySelector('.discoverMore')
      report()
     }
     else paint(c)
    }
    return c
   }).catch(e=>{card.firstChild.removeAttribute('aria-busy');promise=null;throw e})
   card.onclick=()=>{if(!busy())openPanel(card,hit,kind,card.preview)}
   paint();track.append(card)
   if(!hit.Art&&name!=='YouTube'){card.firstChild.setAttribute('aria-busy','true');observer.observe(card)}
  }
  report()
  function loadShelf(name,kind,title,query){
   const section=rows.appendChild(document.createElement('section'))
   section.hidden=true
   section.innerHTML='<div class="shelfTitle"><h3>'+esc(title)+'</h3></div><div class="discoveryTrack"></div>'
   const track=section.lastChild
   return api('discover',{Service:name,Kind:kind,URL:query},signal).then(hits=>{
    if(signal.aborted||!hits?.length)return
    const fresh=hits.filter(hit=>{
     const key=discoveryKey(hit.URL)
     if(!key||displayed.has(key))return false
     if(saved.has(key)){excluded=true;return false}
     displayed.add(key);return true
    })
    if(!fresh.length)return
    if(picks&&name===favorite&&!query&&fresh.length>12){
     for(const hit of fresh.splice(12,6)){
      picks.parentElement.hidden=false;addCard(picks,hit,name,kind,picks.childElementCount+1)
     }
    }
    section.hidden=false
    arrUI.shelf(track,title)
    arrUI.discoveryPage(track,title,fresh,hit=>addCard(track,hit,name,kind,track.childElementCount),q?40:12)
   }).catch(()=>failed.add(name)).finally(()=>{pending--;report()})
  }
  for(const [name,kind,title,topic] of personal)loadShelf(name,kind,topic+' · '+title+' · '+name,topic)
  if(picks)rows.append(picks.parentElement)
  for(const [name,kind,title] of jobs)loadShelf(name,kind,title==='TV shows'?title+' · '+name:title,q)
  if(!q){

   const more=document.createElement('button')
   more.type='button';more.className='discoverMore';more.textContent='Discover more topics'
   const controls=rows.appendChild(document.createElement('div'))
   controls.className='actions'
   const choice=controls.appendChild(document.createElement('select'))
   choice.setAttribute('aria-label','Recommendation topic')
   for(const topic of topics)if(!interests.includes(topic))choice.add(new Option(topic,topic))
   controls.append(more)
   more.onclick=async()=>{
    more.disabled=true
    const topic=choice.value
    choice.disabled=true
    const before=displayed.size
    const targets=jobs.filter(([name])=>name==='YouTube')
    const batch=targets.length?targets:jobs
    pending+=batch.length;report()
    const loads=batch.map(([name,kind,title])=>loadShelf(name,kind,topic+' · '+title+' · '+name,topic))
    rows.append(controls)
    await Promise.all(loads)
    if(signal.aborted)return
    if(displayed.size===before)status.textContent='No new matches for '+topic+'. Try another topic.'
    choice.remove(choice.selectedIndex)
    choice.disabled=more.disabled=false
    if(!choice.options.length)controls.remove()
   }
  }
 }
 form.onsubmit=e=>{e.preventDefault();run(true)}
 source.onchange=type.onchange=videos.onchange=()=>run()
 input.oninput=()=>{if(!input.value.trim())run()}
 if(playlistLink){
  type.value='Playlists'
  source.value='YouTube'
  input.value=playlistLink==='new'?'':playlistLink
  input.placeholder='Search YouTube playlists or paste a playlist URL'
  $('urlHelp').textContent='Subscribe to one playlist. Future checks for new videos anywhere in the list.'
  historyButtons();run();return
 }
 if(!input.value&&terms.includes(sessionStorage.getItem('playarr.lastQuery')))input.value=sessionStorage.getItem('playarr.lastQuery')
 input.addEventListener('input',()=>{if(!input.value)sessionStorage.removeItem('playarr.lastQuery')})
 historyButtons();run()
}
function wizard(discover=false,playlistLink=''){
 view=discover?'Discover':'Add';channel='';render();main.scrollTop=0
 const scope=category==='All'?'TV Shows':category
 const label=k=>k==='Creators'?'Content Creators':k
 main.innerHTML='<div class="bar"><h2>Add New'+' · '+label(scope)+'</h2>'+button('Library','‹ Library')+'</div><form class="body workspace" id="discover"><div class="searchLine"><input required id="url" aria-label="Search or paste a URL" type="search" autocomplete="off"><button type="submit" class="primary">Search</button></div><small class="muted" id="urlHelp"></small><div class="spread"><p class="muted" id="sources"></p><span id="ytOption"><label><input type="checkbox" id="includeYT"> Include YouTube</label></span></div><p class="danger" role="alert"></p><div id="hits"></div></form>'
 const form=$('discover'),cache=new Map()
 const target=()=>scope
 const input=$('url'),hits=$('hits'),message=form.querySelector('.danger')
 let delay,controller,drawer,saving=false
 if(discover||scope==='Playlists')return combinedDiscovery(form,openPanel,closePanel,()=>saving,playlistLink||(!discover?'new':''))
 function closePanel(){
  if(saving||!drawer)return
  const back=drawer.back
  drawer.remove();drawer=null
  if(back?.isConnected)back.focus({preventScroll:true})
 }
 function schedule(immediate=false){
  if(saving)return
  closePanel()
  clearTimeout(delay);controller?.abort();cache.clear()
  const abort=new AbortController()
  controller=abort
  const kind=target(),creator=kind==='Creators'
  let q=input.value.trim()
  q=normalizeDiscoveryLink(q)
  $('urlHelp').textContent=creator?'Paste a YouTube URL or @handle, a public Vimeo link (experimental), or a Twitch channel, past broadcast or clip.':'Paste an SVT Play, TV4 Play, NRK TV, DRTV or Yle Areena '+(kind==='Movies'?'movie':'series')+' URL to preview it directly.'
  $('ytOption').hidden=kind!=='Movies'
  input.setAttribute('aria-describedby','urlHelp')
  input.placeholder=creator?'Search YouTube or paste a creator link':'Search '+kind.toLowerCase()+' or paste a link'
  const providers=creator?['YouTube']:['SVT Play','TV4 Play',...(kind==='TV Shows'?['NRK TV']:[]),...((kind==='Movies'&&$('includeYT').checked)?['YouTube']:[])]
  if(kind==='TV Shows'){
   const enabled=providers.filter(k=>!disabledSources[k]&&!sourceRules[k]?.NoSearch)
   $('urlHelp').textContent=enabled.length?'Search '+enabled.join(', ')+' by title or paste a Nordic provider link.':'Paste a Nordic provider link or enable interactive search in Settings → Services.'
  }
  $('sources').textContent=''
  hits.replaceChildren();message.textContent=''
  if(q.length<2)return
  const direct=/^(https:\/\/|@|UC[\w-]{22}$)/i.test(q)
  if(direct){
   const name=service({Source:q})
   if(discover&&disabledSources[name]){message.textContent='This service is disabled.';return}
   const play=!['YouTube','Twitch','Vimeo'].includes(name)
   if(q.startsWith('https://')&&name==='YouTube'&&!/^https:\/\/(?:(?:www|m|music)[.])?(?:youtube[.]com|youtu[.]be)\//i.test(q)){
    message.textContent='Use a supported provider link.'
    return
   }
   if(creator&&play||!creator&&!play&&!(name==='YouTube'&&kind==='Movies'&&$('includeYT').checked)){
    message.textContent=creator?'Use TV Shows or Movies for this link.':'Use Content Creators for this link.'
    return
   }
  }
  $('sources').setAttribute('role','status')
  $('sources').textContent='Searching…'
  delay=setTimeout(async()=>{
   if(!form.isConnected)return
   const sources=direct?['Direct link']:providers.filter(k=>!disabledSources[k]&&!sourceRules[k]?.NoSearch);if(!sources.length){$('sources').textContent='';message.textContent='Enable a source under Settings → Services.';return}
   const host=hits.appendChild(document.createElement('section'))
   const count=host.appendChild(document.createElement('p'))
   count.className='resultCount'
   const update=()=>{
    if(!host.isConnected)return
    const n=host.querySelectorAll('article:not([hidden])').length
    const remaining=host.querySelectorAll('[data-preview=waiting],[aria-busy=true]').length
    count.textContent=n+(n===1?' result':' results')
    $('sources').textContent=remaining?'Fetching metadata · '+remaining+' remaining':searching?'Searching…':''
   }
   let searching=true
   await Promise.all(sources.map(async provider=>{
    try{
     const list=direct?[{Title:creator?service({Source:q})+' creator':kind==='Movies'?'Movie':'TV show',URL:q}]:await api('search',{Service:provider,URL:q,Kind:kind},abort.signal)
     if(!host.isConnected)return
     const jobs=[]
     for(const hit of list||[]){
      if(provider==='SVT Play'&&hit.URL.includes('/video/')!==(kind==='Movies'))continue
      const card=document.createElement('article')
      card.hidden=provider==='TV4 Play'||(provider==='SVT Play'&&kind==='TV Shows'&&!direct)
      card.dataset.rank=String(list.indexOf(hit))
      host.insertBefore(card,Array.from(host.querySelectorAll('article')).find(x=>Number(x.dataset.rank)>Number(card.dataset.rank))||null)
      card.className='panel showResult';card.tabIndex=0;card.setAttribute('role','button')
      let existing
      function paint(c){
       existing=channels.find(x=>!x.Single&&(x.Source===hit.URL||x.ID===c?.ID||hit.URL.endsWith('/'+x.ID)))
       const title=c?.Title||hit.Title
       card.setAttribute('aria-label',(existing?'Open ':'Configure ')+title)
       card.innerHTML=art(c,provider)+'<div><h3>'+esc(title)+(existing?' <small class="inLibrary">✓ In library</small>':'')+'</h3>'+(c?showFacts(c):'<small>'+esc(provider)+'</small>')+'<p class="muted">'+esc(c?.Overview||'')+'</p></div>'
      }
      paint()
      card.dataset.preview='waiting'
      const hint=card.querySelector('p.muted')
      hint.textContent='Waiting for metadata…'
      let pending
      const load=()=>{
       if(pending)return pending
       card.setAttribute('aria-busy','true')
       hint.textContent=''
       const key=kind+'|'+hit.URL
       if(!cache.has(key))cache.set(key,api('preview',{URL:hit.URL,Kind:kind},abort.signal).catch(e=>{if(!abort.signal.aborted)cache.delete(key);throw e}))
       pending=cache.get(key).then(c=>{
        if(card.isConnected){
         paint(c)
         card.dataset.preview='ready'
         if(!direct&&((c.Kind||'Creators')!==kind||provider==='SVT Play'&&kind==='TV Shows'&&!c.Videos?.length||!existing&&kind!=='TV Shows'&&!c.Videos.some(v=>v.Status==='Available')))card.remove()
         else card.hidden=false
        }
        return c
       }).catch(e=>{
        pending=null
        card.dataset.preview='failed'
        card.hidden=false
        hint.textContent=direct?e.message.trim()+' Select to retry.':'Metadata unavailable. Select to retry.'
        hint.title=e.message
        throw e
       }).finally(()=>{card.removeAttribute('aria-busy');update()})
       return pending
      }
      card.onclick=e=>{
       if(e.target.closest('a')||saving)return
       if(existing){category=libraryKind(existing);main.scrollTop=0;channel=existing.ID;view='Library';$('search').value='';render();return}
       openPanel(card,hit,kind,load)
      }
      card.onkeydown=e=>{if(e.target===card&&['Enter',' '].includes(e.key)){e.preventDefault();card.click()}}
      if(provider==='NRK TV'&&jobs.length>=3){card.dataset.preview='idle';hint.textContent='Select to load NRK TV details.';continue}
      jobs.push(()=>card.dataset.preview==='waiting'?load().catch(()=>{}):undefined)
     }
     update()
     for(const job of jobs){if(!host.isConnected)break;await job()}
    }catch(e){if(host.isConnected)message.textContent=provider+' · '+e.message}
   }))
   searching=false;update();if(host.isConnected&&!host.querySelector('article:not([hidden])')&&!message.textContent)message.textContent='No matches. Try the original title or paste a provider link.'
  },immediate?0:350)
 }
 function art(c,fallback){
  const src=c?.Details?.Image?.Medium||c?.Art||c?.Avatar||image(c?.Videos?.[0])
  return src?'<img loading="lazy" alt="" src="'+esc(src)+'">':'<div class="placeholder">'+esc(fallback)+'</div>'
 }
 async function openPanel(card,hit,kind,load){
  closePanel()
  const panel=drawer=document.createElement('aside')
  panel.dismiss=closePanel;panel.id='addPanel';panel.back=document.activeElement?.matches('.arrFeature')?document.activeElement:card;panel.setAttribute('aria-label','Add to library')
  panel.innerHTML='<div class="spread"><h2>Add to library</h2><button aria-label="Close">×</button></div><div role="status">Loading details…</div>'
  main.append(panel)
  panel.querySelector('button').onclick=closePanel
  panel.querySelector('button').focus({preventScroll:true})
  panel.onkeydown=e=>{if(e.key==='Escape')closePanel()}
  const content=panel.lastChild
  try{
   const c=await load()
   if(discover||isYouTubePlaylist(c))kind=c.Kind||'Creators'
   if(!panel.isConnected)return
   const owned=channels.find(x=>!x.Single&&x.ID===c.ID)
   if(owned){closePanel();channel=owned.ID;category=libraryKind(owned);view='Library';$('search').value='';main.scrollTop=0;render();return}
   if((c.Kind||'Creators')!==kind)throw Error('Open '+label(c.Kind||'Creators')+' to add this title.')
   const available=c.Videos.filter(v=>v.Status==='Available').length
   if(!available&&kind!=='TV Shows')throw Error('No available videos for this title.')
   content.removeAttribute('role')
   content.innerHTML='<div class="addSummary">'+art(c,service(c))+'<div><h2>'+esc(c.Title)+'</h2>'+showFacts(c)+'</div></div><p class="muted">'+esc(c.Overview||'')+'</p><form>'+(kind==='Movies'?movieInputs(c):'')+'<label>Quality<select name="profile"><option value="">Provider default</option></select></label><label>Monitor<select name="monitor">'+options(monitorModes(kind),'Future')+'</select><small data-policy-help></small></label>'+(kind==='TV Shows'?'<label>Season folders<select name="seasons"><option value="">Use library settings</option><option value="yes">Create season folders</option><option value="no">Save in show folder</option></select></label>':'')+'<label>Tags<input name="tags" placeholder="Comma-separated tags"></label><p class="muted">'+(!c.Source?'Adding lists all public uploads. Future monitoring leaves the back catalogue available for manual download.':available?available+' available now. Choose what to queue under Monitor.':'No episodes available yet. Use Future to queue new releases automatically.')+'</p><p role="alert" class="danger"></p><div class="actions"><button type="button">Cancel</button><button class="primary">Add to library</button></div></form>'
   const add=content.querySelector('form'),fields=add.elements,submit=add.querySelector('.primary')
   add.querySelector('.actions button').onclick=closePanel
   if(isYouTubePlaylist(c))add.querySelector('p.muted').textContent='YouTube playlist · '+available+' available. Automatic downloads skip videos already saved or queued in other subscriptions.'
   const help={Off:'Download manually.',Future:'Only new releases will be queued.',All:'Queue all available videos and future releases.',Missing:'Queue missing videos from the existing catalogue.',Recent:'Queue releases from the last 30 days.',Pilot:'Queue the first episode of the first season.'}
   fields.monitor.onchange=()=>add.querySelector('[data-policy-help]').textContent=help[fields.monitor.value]
   fields.monitor.onchange()
   api('profile-list').then(names=>names.forEach(n=>fields.profile.add(new Option(n,n)))).catch(()=>{})
   add.onsubmit=async e=>{
    e.preventDefault()
    if(saving)return
    saving=true;submit.disabled=true;submit.textContent='Adding…'
    try{
     const job=await api('add',{Background:true,Title:c.Title,Artwork:c.Avatar||c.Art||hit.Art,URL:kind==='Creators'&&/^UC[\w-]{22}$/.test(c.ID)?'https://www.youtube.com/channel/'+c.ID:hit.URL,Kind:kind,Channel:c.ID,IMDb:fields.IMDb?.value.trim(),Year:fields.Year?.value.trim(),Profile:fields.profile.value,Mode:fields.monitor.value,Monitor:fields.monitor.value!=='Off',Tags:fields.tags.value.trim(),SeasonFolders:fields.seasons?.value?fields.seasons.value==='yes':null})
     saving=false;closePanel();watchLibraryAdd(job.Token,c.Title)
     category=libraryKind(c);channel='';view='Library';$('search').value='';libraryLetter='';await sync(true)
    }catch(err){add.querySelector('.danger').textContent=err.message}
    finally{saving=false;submit.disabled=false;submit.textContent='Add to library'}
   }
  }catch(e){content.setAttribute('role','alert');content.textContent=e.message}
 }
 form.onsubmit=e=>{e.preventDefault();schedule(true)}
 input.oninput=e=>{if(!e.isComposing)schedule()}
 input.oncompositionend=()=>schedule()

 $('includeYT').onchange=()=>schedule()
 schedule();input.focus()
}
main.addEventListener('contextmenu',e=>{
 const more=e.target.closest('.catalogue article,.catalogue tr')?.querySelector('[data-act=editItem]')
 if(more){e.preventDefault();more.click()}
})
document.onclick=async ev=>{
 const b=ev.target.closest('[data-act]');if(!b)return
 const act=b.dataset.act
 rememberLibrary()
 if(act==='pauseJobs'||act==='resumeJobs'){try{await queueAction(act==='pauseJobs')}catch(err){error(err)}return}
 if(act==='seasonQueue'){
 ev.preventDefault()
 const c=channels.find(x=>x.ID===channel)
 const ids=new Set([...b.closest('details').querySelectorAll('.row[data-v]')].map(row=>row.dataset.v))
 const IDs=c.Videos.filter(v=>ids.has(v.ID)&&canQueue(c,v)).map(v=>v.ID)
 if(!IDs.length||!await ask('Queue '+IDs.length+' eligible episode'+(IDs.length===1?'':'s')+' from '+c.Title+' · '+b.dataset.label+'? This includes episodes hidden by filters.'))return
 b.disabled=true
 try{await command({Op:'bulk',Channel:c.ID,IDs});await sync(true);notifySuccess('Queued '+IDs.length+' · '+b.dataset.label)}
 catch(e){b.disabled=false;error(e)}
 return
 }
 if(['hold','resume','first','stop'].includes(act)){
 const item=b.closest('[data-v]').dataset
 if(act==='stop'&&!await ask('Cancel this download and discard the partial transfer?'))return
 try{await command({Op:act,Channel:item.c,Video:item.v});await sync(true)}catch(e){error(e)}
 return
 }
 if(act==='videoDetails'||act==='watch'){
  const item=b.closest('[data-v]').dataset,c=channels.find(x=>x.ID===item.c)
  const v=c?.Videos.find(x=>x.ID===item.v)
  if(v){if(act==='watch')watchLocal(c,v);else videoDetails(c,v)}
  return
 }
 if(act==='advanced'){
 advanced=!advanced;localStorage.setItem('advanced',advanced)
 b.textContent=advanced?'Hide advanced':'Show advanced'
 main.querySelectorAll('#dash details').forEach(el=>el.open=advanced)
 return
 }
 if(act==='expand'||act==='collapse'){main.querySelectorAll('details[data-group]').forEach(x=>x.open=act==='expand');return}
 if(act==='resetLibrary'){libraryLetter='';libraryPrefs.Filter=libraryPrefs.Provider='All';localStorage.setItem('libraryPrefs:'+category,JSON.stringify(libraryPrefs));$('search').value='';localStorage.setItem('libraryPrefs',JSON.stringify(libraryPrefs));render();return}
 if(act==='allNames'){
 modal.innerHTML='<div class="spread"><h2>Library rename preview</h2>'+button('close','Close')+'</div><p>Preview only. Open a title to review changes and rename selected files.</p><div id="allNames"></div>'
 showDrawer()
 const host=$('allNames')
 for(const b of main.querySelectorAll('.libopen')){
 if(!modal.open||!host.isConnected)return
 const c=channels.find(c=>c.ID===b.dataset.c)
 const el=document.createElement('details');host.append(el)
 el.textContent='Checking '+c.Title+'…'
 try{
 const plan=await api('rename-preview',{Channel:c.ID,Detailed:true})
 const files=(plan.Files||[]).filter(f=>!f.Note)
 if(plan.Folder)files.unshift({Current:plan.Current,Proposed:plan.Folder})
 el.innerHTML='<summary>'+esc(c.Title)+' · '+files.length+' changes</summary>'+files.map(f=>'<p>'+esc(f.Current)+' → '+esc(f.Proposed)+'</p>').join('')
 }catch(e){el.textContent=c.Title+' · '+e.message}
 }
 return
 }
 if(act==='batch'){try{await batchTitles()}catch(e){error(e)}return}
 if(act==='open'){if(modal.contains(b))modal.close();returnScroll=main.scrollTop;sessionStorage.setItem('playarr.librarySearch',$('search').value)}
 if(act==='Library'&&channel&&!b.closest('nav')){channel='';view='Library';$('search').value=sessionStorage.getItem('playarr.librarySearch')||'';render();main.scrollTop=returnScroll;return}
 if(act==='open')category=libraryKind(channels.find(c=>c.ID===b.dataset.c))
 if(act==='logout'){await fetch('logout',{method:'POST'});location.reload();return}
 if(act==='category'){if(view==='Library'&&!channel)scrollByCategory.set(category,main.scrollTop);category=b.dataset.kind;view='Library';channel='';$('search').value='';render();main.scrollTop=scrollByCategory.get(category)||0;return}
 if(act==='editItem'){configureItem(channels.find(c=>c.ID===(b.dataset.c||channel))).catch(error);return}
 if(configPages.includes(act)||systemPages.includes(act)){dashboard(act);return}
 if(mediaPages.includes(act)){channel='';view=act;$('search').value='';render();main.scrollTop=0;return}
 if(act==='Import'){importPage(b.dataset.kind).catch(error);return}
 if(act==='Transcoding'){arrUI.conversions(settingHost(act,'Remote Transcoding'),false);return}
 if(act==='access'||act==='links'){preferences(act).catch(error);return}
 if(act==='settings'){setup();return}
 if(act==='close'){modal.oncancel=null;modal.close();return}
 if(act==='playlistAdd'){wizard(true,'https://www.youtube.com/playlist?list='+encodeURIComponent(b.dataset.list));return}
 if(act==='Discover'){wizard(true);return}
 if(act==='add'){
  if(b.dataset.kind)category=b.dataset.kind
  wizard()
  $('url').focus()
  return
 }
 if(act==='Library'&&b.closest('nav'))category='All'
 if(['Settings','Direct','Library','Queue','Completed','Failed','open'].includes(act)){channel=b.dataset.c||'';view=channel?'Library':act;$('search').value='';main.scrollTop=0;render();if(act==='Library')main.scrollTop=scrollByCategory.get(category)||0;return}
 if(busy)return
 const c=channels.find(c=>c.ID===(b.dataset.c||channel))
 if(act==='rename'){
  b.disabled=true
  try{
   const plan=await api('rename-preview',{Channel:c.ID,Detailed:true})
   if(channel!==c.ID)return
   renameDrawer(plan,async(indexes,Folder)=>{
    try{await sys('rename',{ID:c.ID,Files:indexes.map(i=>plan.Files[i]),Folder,Name:plan.Current,Root:plan.Base})}
    finally{await sync(true)}
   })
  }catch(e){error(e)}finally{b.disabled=false}
  return
 }
 if(act==='delete'&&!await arrConfirm('Remove from library','Remove '+c.Title+' from the library and stop monitoring? Files will stay on disk.'))return
 if(act==='monitor'){configureItem(c,true).catch(error);return}
 const item=b.closest('[data-v]')?.dataset
 busy=true;b.disabled=true
 try{
  const target={Channel:item?.c||b.dataset.c||channel,Video:item?.v}
  if(act==='refresh'){
   await api('scan',target)
   await sync(true)
   notifySuccess('Files scanned · Refreshing metadata')
  }
  await api(act,target)
  if(act==='scan')notifySuccess('Local files scanned')
  if(act==='delete')channel='';await sync(true)}catch(e){error(e)}finally{busy=false;b.disabled=false}
}
const lookup=$('search'),matches=document.createElement('div')
matches.id='matches';matches.hidden=true;document.body.append(matches)
let cursor=-1
function suggest(){
 const q=lookup.value.trim().toLowerCase(),r=lookup.getBoundingClientRect()
 cursor=-1;matches.hidden=!q
 if(!q)return
 const w=Math.min(innerWidth-20,Math.max(310,r.width))
 Object.assign(matches.style,{width:w+'px',left:Math.max(10,Math.min(innerWidth-w-10,r.left))+'px',top:r.bottom+5+'px'})
 const hits=channels.filter(c=>!c.Single&&[c.Title,c.Details?.Name,c.Details?.Externals?.IMDB,c.Tags,c.Folder].some(x=>x?.toLowerCase().includes(q)))
 matches.innerHTML='<small>LIBRARY · '+hits.length+' matches</small>'+hits.map(c=>{
 const src=cover(c)
 return '<button data-act="open" data-c="'+esc(c.ID)+'">'+(src?'<img loading="lazy" alt="" src="'+esc(src)+'">':'▶')+'<span>'+esc(c.Title)+'<small>'+service(c)+' · '+esc(c.Kind||'Content Creators')+'</small></span></button>'
 }).join('')
}
lookup.oninput=lookup.onfocus=suggest
lookup.onkeydown=e=>{
 if(e.key==='Escape'){matches.hidden=true;return}
 const items=[...matches.querySelectorAll('button')]
 if(matches.hidden||!items.length)return
 if(e.key==='Enter'){e.preventDefault();items[Math.max(cursor,0)].click();return}
 if(!['ArrowDown','ArrowUp'].includes(e.key))return
 e.preventDefault();cursor=(cursor+(e.key==='ArrowDown'?1:cursor<0?0:-1)+items.length)%items.length
 items.forEach((b,i)=>b.classList.toggle('focused',i===cursor));items[cursor].scrollIntoView({block:'nearest'})
}
document.addEventListener('click',e=>{if(e.target!==lookup)matches.hidden=true})
document.addEventListener('focusin',e=>{if(e.target!==lookup&&!matches.contains(e.target))matches.hidden=true})
function cover(c){return desk.artwork(c.ID)||c.Details?.Image?.Medium||c.Art||c.Videos[0]?.Thumb||image(c.Videos[0])}
document.addEventListener('visibilitychange',()=>{if(!document.hidden&&!busy)sync().catch(error)})
async function poll(){try{if(!busy)await sync()}catch(e){error(e)}finally{setTimeout(poll,document.hidden?15000:liveVideos.size?1000:3500)}}
let storage,disabledSources={},sourceRules={}
function chooseFolder(field){
 const picker=document.createElement('dialog')
 picker.id='picker';picker.setAttribute('aria-label','Select a folder')
 document.body.append(picker)
 picker.onclose=()=>picker.remove()
 picker.showModal()
 async function show(path){
  picker.innerHTML='<h2>Select a folder</h2><p style="overflow-wrap:anywhere"></p><div class="folderList">Loading…</div><footer class="actions"><button>Cancel</button></footer>'
  picker.querySelector('p').textContent=path||'Available locations'
  picker.querySelector('button').onclick=()=>picker.close()
  const list=picker.querySelector('div')
  function add(parent,title,action){
   const b=document.createElement('button')
   b.textContent=title
   b.style.cssText='text-align:left;overflow-wrap:anywhere;white-space:normal'
   b.onclick=action
   parent.append(b)
   return b
  }
  try{
   const data=await api('folders?path='+encodeURIComponent(path))
   list.replaceChildren()
   if(path)add(list,'↑ Up one level',()=>show(data.Parent))
   for(const dir of data.Folders)add(list,'▸ '+(path?dir.split('/').pop():dir),()=>show(dir))
   if(!data.Folders.length)list.append(path?'No visible subfolders.':'No accessible locations. Check shared folder permissions.')
   if(path)add(picker.querySelector('footer'),'Use this folder',()=>{
    field.value=path
    field.dispatchEvent(new Event('input',{bubbles:true}));field.dispatchEvent(new Event('change',{bubbles:true}))
    picker.close()
    field.focus()
   }).className='primary'
  }catch(error){
   list.textContent=error.message
   add(list,'Back to locations',()=>show(''))
  }
 }
 show('')
}
async function setup(){
 if(storage.Ready)return dashboard('Downloads')
 const modal=$('modal')
 let temp=storage.Temp
 const paths={...storage}
 const defaults=rootsUI
 for(const k in defaults)paths[k]=paths[k]||storage.Media.replace(/\/+$/,'')+'/'+defaults[k]
 modal.oncancel=e=>e.preventDefault()
 function step(n){
 const first=n===1
 const title=first?'Choose your library folders':'Choose a temporary folder'
 const hint=first?'Use writable folders on the server. Existing videos stay where they are.':'Allow enough space for the largest video and its audio. PlayArr clears temporary files after each download.'
 const roots=Object.entries(rootsUI).map(([k,name])=>'<label>'+name+'<input id="'+k+'" required pattern="/.*" value="'+esc(paths[k]||'')+'"></label>').join('')
 modal.innerHTML=`<form class="storageSetup">
  <div class="spread"><b>Welcome to PlayArr</b><small>Step ${n} of 2</small></div>
  <progress aria-label="Setup progress" value="${n}" max="2"></progress>
  <h2>${title}</h2><p class="muted">${hint}</p>
  ${first?roots:'<label>Temporary folder<input id="path" required autofocus autocomplete="off" value="'+esc(temp)+'"></label>'}
  <p class="danger" role="alert"></p>
  <div class="actions">${first?'':'<button type="button" id="back">Back</button>'}
   <button class="primary">${first?'Next →':'Check folders and save'}</button>
  </div>
 </form>`
 showDrawer()
 const path=$('path')
 for(const field of [path,...Object.keys(rootsUI).map(k=>$(k))].filter(Boolean)){
  const label=field.closest('label')
  label.htmlFor=field.id
  const row=document.createElement('div')
  row.className='folderInput'
  label.after(row)
  const btn=document.createElement('button')
  btn.type='button'
  btn.textContent='Browse…'
  btn.onclick=()=>chooseFolder(field)
  field.style.minWidth='0'
  row.append(field,btn)
 }
 if(!first)$('back').onclick=()=>{temp=path.value;step(1)}
 modal.querySelector('form').onsubmit=async ev=>{
 ev.preventDefault()
 const form=ev.target,err=form.querySelector('.danger')
 if(!first&&!path.value.trim().startsWith('/')){err.textContent='Start the path with /';return}
 if(first){
 for(const k of Object.keys(rootsUI))paths[k]=$(k).value.trim()
 step(2);return
 }
 temp=path.value.trim()
 const send=form.querySelector('.primary')
 send.disabled=true
 try{
 storage=await api('storage',{TV:paths.TV,SVTMovies:paths.SVTMovies,YouTube:paths.YouTube,Temp:temp})
 modal.oncancel=null;modal.close();await sync(true);desk.hub.guide()
 }catch(e){err.textContent=e.message+(/permission denied/i.test(e.message)?' Grant the PlayArr package account read/write access to the selected share in DSM Control Panel.':'');send.disabled=false}
 }
 }
 step(1)
}
async function boot(){
 try{storage=await api('storage');disabledSources=storage.Disabled||{};sourceRules=storage.Sources||{};if(!storage.Ready)setup();else if(location.hash.startsWith('#add=')){
 const params=new URLSearchParams(location.hash.slice(1)),link=params.get('add')
 history.replaceState(null,'',location.pathname+location.search)
 if(/^https:\/\/(www[.]|m[.])?(youtube[.]com|youtu[.]be|svtplay[.]se|tv4play[.]se|tv[.]nrk[.]no|dr[.]dk|areena[.]yle[.]fi|(?:player[.])?vimeo[.]com|(?:clips[.])?twitch[.]tv)\//i.test(link)){
 category=['Creators','Movies','TV Shows'].includes(params.get('kind'))?params.get('kind'):'TV Shows'
 wizard();$('url').value=link
 }
 };poll()}
 catch(e){error(e);setTimeout(boot,4000)}
}
boot()
function connectionState(data){
 return `<div class="connectionState"><span data-ok="${!!data.Plex&&!!data.Token&&!data.Rules?.Plex?.Disabled}">● Plex · ${data.Rules?.Plex?.Disabled?'Disabled':data.Plex&&data.Token?'Configured':'Not configured'}</span><span data-ok="${!!data.Jellyfin&&!data.Rules?.Jellyfin?.Disabled}">● Jellyfin · ${data.Rules?.Jellyfin?.Disabled?'Disabled':data.Jellyfin?'Configured':'Not configured'}</span><span data-ok="${!!data.Key}">● API · ${data.Key?'Configured':'No key'}</span></div>`
}
function connectionPage(host,data){
 const triggers={Import:'File Import',Upgrade:'File Upgrade',Complete:'Import Complete',Rename:'Rename',Add:'Series Add',Delete:'Series Delete',FileDelete:'Episode File Delete',UpgradeDelete:'Episode File Delete for Upgrade'}
 const chosen=r=>r.Triggers??(r.SkipDownload?[]:['Import','Upgrade','Rename','Delete','FileDelete','UpgradeDelete'])
 const labels={Plex:'Plex Media Server',Discord:'Discord',Slack:'Slack',Webhook:'Custom webhook',TV4Token:'TV4 Play',Gotify:'Gotify',Ntfy:'ntfy',Telegram:'Telegram',Jellyfin:'Jellyfin',Emby:'Emby'}
 const types=['Plex','Jellyfin','Emby','Discord','Slack','Webhook','Ntfy','Gotify','Telegram']
 if(!data.Token)data={...data,Plex:''}
 const available=types.filter(k=>!data[k])
 for(const id of data.Webhooks||[]){
  if(!/^Webhook-[a-zA-Z0-9]+$/.test(id))continue
  types.push(id)
  labels[id]=labels.Webhook+' · '+id.slice(-6)
  data[id]=true
 }
 if(data.Webhook){
  labels['Webhook-new']=labels.Webhook
  available.push('Webhook-new')
 }
 host.className='connections'
 function card(k){
  const r=data.Rules?.[k]||{}
  const tags=k==='Plex'?chosen(r).map(x=>triggers[x]).filter(Boolean).map(esc):[!r.SkipDownload&&'Downloaded',!['Jellyfin','Emby'].includes(k)&&!r.SkipFailed&&'Failed'].filter(Boolean)
  return `<button data-provider="${k}"><strong>${esc(r.Name||labels[k])}</strong>${desk.stamp(k)}
   <small>${r.Name?labels[k]+' · ':''}<span class="${r.Disabled?'muted':'activeLink'}">● ${r.Disabled?'Disabled':'Enabled'}</span></small>
   <div>${tags.map(t=>'<span class="eventTag">'+t+'</span>').join('')}</div></button>`
 }
 host.innerHTML='<h3>Connections</h3><div class="arrServers">'+types.filter(k=>data[k]).map(card).join('')+'<button type="button" class="arrAdd" data-add-link><strong>＋</strong>Add connection</button></div>'
 host.querySelectorAll('[data-provider]').forEach(b=>b.onclick=()=>edit(b.dataset.provider))
 connectionPicker(host,available.map(k=>[labels[k],()=>edit(k)]))
 function edit(k){
  const server=['Emby','Jellyfin'].includes(k),tv=k==='TV4Token',plex=k==='Plex',existing=!!data[k],rule=data.Rules?.[k]||{}
  const secret=plex?'Token':k.startsWith('Webhook-')?'Webhook':k
  const check=(id,title,off)=>`<label><input id="${id}" type="checkbox" ${off?'':'checked'}> ${title}</label>`
  modal.innerHTML=`<h2>${existing?'Edit':'Add'} ${labels[k]}</h2><form id="linkEditor"><div class="drawerBody">
   ${tv?'':`<label>Name<input id="linkName" maxlength="80" placeholder="${labels[k]}" value="${esc(rule.Name||'')}"></label>${check('linkEnabled','Enabled',rule.Disabled)}`}
   ${plex?`<button id="plexLogin" data-login type="button">${existing?'Reconnect':'Sign in'} with Plex</button>
   <label>Server<select required name="Address" id="linkURL"><option value="${esc(data.Plex||'')}">${esc(data.Plex||'Sign in to discover servers')}</option></select></label>
   <label>Library<select id="plexSection" name="Section"><option value="">Match folders automatically</option>${data.Section?`<option selected value="${esc(data.Section)}">Saved library ${esc(data.Section)}</option>`:''}</select></label>
 <small>Leave blank to match media folders automatically. Select a library to send every scan there.</small>`:
   server?`<label>Server URL<input type="url" id="mediaURL" placeholder="http://server:8096" ${existing?'':'required'}></label>
   <label>API key<input id="mediaSecret" type="password" autocomplete="off" ${existing?'':'required'}></label>
   <small>${existing?'Leave both fields blank to keep the current connection. Enter both to replace it.':'Include any server path prefix. Enter the key separately.'}</small>`:
   `<label>${tv?'Playback token':k==='Ntfy'?'Topic URL':k==='Gotify'?'Message endpoint with ?token=…':k==='Telegram'?'Bot sendMessage URL with ?chat_id=…':'Webhook URL'}<input type="password" autocomplete="off" id="linkSecret" ${(plex?data[secret]:existing)?'placeholder="Saved · leave blank to keep"':'required'}></label>`}
   ${tv?'':plex?`<h3>Notification triggers</h3>
   <p class="muted">Select when Plex should scan the affected folder. Series events also apply to movies and creators.</p>
   <div class="plexEvents">${Object.entries(triggers).map(([id,name])=>check('trigger'+id,'On '+name,!chosen(rule).includes(id))).join('')}</div>
   <small>Import Complete runs after the last successful file in a title’s queue or a library import. An upgrade replaces the previous file in one step. Matching triggers share one scan.</small>
   <p class="muted">Test checks access without starting a scan.</p>`:
   `<h3>Triggers</h3>${check('onDownload','Download completed',rule.SkipDownload)}${server?'':check('onFailure','Download failed',rule.SkipFailed)}
   <p class="muted">${server?'Test checks server access. Downloads trigger a library scan.':'Test sends a sample notification to this destination.'}</p>`}
   <p role="status" id="linkResult"></p></div><div class="actions">
   ${existing?'<button type="button" class="danger" id="removeLink">Remove</button>':''}
   ${tv?'':'<button type="button" id="testLink">Test</button>'}
   <button type="button" data-act="close">Cancel</button><button class="primary">Save</button></div></form>`
  const form=$('linkEditor'),result=$('linkResult')
  let session=''
  if(plex||k==='Jellyfin')playbackPanel(form,k,existing)
  if(plex)arrUI.plexLogin(form,modal,result,false,data.Plex,id=>session=id)
  async function send(action){
   const remove=action==='remove'
   if(remove&&!await ask('Remove '+labels[k]+' and its saved credentials?'))return
   if(!remove&&(!form.reportValidity()||form.querySelector('select[name]:disabled')))return
   const requests=action==='save'&&plex?await confirmPlayback(form):[]
   if(!requests)return
   const payload={Action:remove?'save':action,Agent:k}
   if(!tv){
    payload.Rule=remove?{}:{Name:$('linkName').value.trim(),Disabled:!$('linkEnabled').checked,SkipDownload:!plex&&!$('onDownload').checked,SkipFailed:server||!plex&&!$('onFailure').checked}
    const r=payload.Rule
    if(plex&&!remove)r.Triggers=Object.keys(triggers).filter(id=>$('trigger'+id).checked)
    if(!remove&&!r.Disabled&&(plex?!r.Triggers.length:r.SkipDownload&&r.SkipFailed)){result.textContent='Select a trigger or disable the connection.';return}
   }
   if(plex){payload.Plex=remove?'':$('linkURL').value;payload.Section=remove?'':$('plexSection').value.trim()}
   if(plex&&!remove&&session)payload.Session=session
   if(server&&!remove){
    const address=$('mediaURL').value.trim(),key=$('mediaSecret').value.trim()
    if(address||key){
     if(!address||!key){result.textContent='Enter both the server URL and API key.';return}
     let url
     try{url=new URL(address)}catch{result.textContent='Enter a valid server URL.';return}
     if(!['http:','https:'].includes(url.protocol)||url.username||url.password||url.search||url.hash){result.textContent='Use an HTTP or HTTPS server URL without credentials or query parameters.';return}
     url.searchParams.set('api_key',key)
     payload[k]=url.href
    }
   }else if(remove||(!plex&&$('linkSecret').value))payload[secret]=remove?'':$('linkSecret').value
   const buttons=form.querySelectorAll('button')
   buttons.forEach(b=>b.disabled=true)
   result.textContent='Working…'
   try{
    const start=performance.now(),next=await api('connect',payload)
    if(action==='test'){desk.checked(k,true);result.textContent='Test succeeded · '+Math.round(performance.now()-start)+' ms';if(host.isConnected)connectionPage(host,data);return}
    const warning=await applyPlayback(requests,false)
    if(form.isConnected)modal.close()
    if(host.isConnected)connectionPage(host,next)
    if(warning)error(new Error(warning))
   }catch(e){if(action==='test'){desk.checked(k,false);if(host.isConnected)connectionPage(host,data)}result.textContent=e.message}finally{buttons.forEach(b=>b.disabled=false)}
  }
  form.onsubmit=e=>{e.preventDefault();send('save')}
  if(existing)$('removeLink').onclick=()=>send('remove')
  if(!tv)$('testLink').onclick=()=>send('test')
  showDrawer()
 }
}
async function preferences(section){
 const modal=settingHost(section,section==='access'?'Security':'Connections')
 let data=await api('connect')
 if(!modal.isConnected)return
 if(section==='links')return connectionPage(modal,data)
 modal.innerHTML=connectionState(data)+desk.apiCopy()+'<h3>Web interface</h3><label><input type="checkbox" id="requireLogin" '+(data.Open?'':'checked')+'> Require sign-in</label><p class="muted">When off, anyone who can reach PlayArr has full administrator access, including settings and the API key. Use only on a trusted network.</p><button class="primary" id="saveAccess">Save access</button><h3>Automation API</h3><label>X-Api-Key<input type="password" id="secret" readonly value="'+esc(data.Key)+'"></label><div class="actions"><button id="showKey">Show</button><button id="rotate">Regenerate</button></div><p class="muted">Send the key with every request to /api/v1/. Try GET /api/v1/system/status or GET /api/v1/queue.</p>'+'<p role="status" id="result"></p>'
 async function submit(b,p){
 const result=$('result')
 b.disabled=true;result.textContent='Working…'
 try{
 const next=await api('connect',p)

 data=next

 if(p.Action==='access'){location.reload();return}
 if(p.Action==='rotate')$('secret').value=data.Key
 $('result').textContent='Saved.'
 }catch(e){result.textContent=e.message}finally{b.disabled=false}
 }
 $('showKey').onclick=ev=>{const show=$('secret').type==='password';$('secret').type=show?'text':'password';ev.target.textContent=show?'Hide':'Show'}
 $('rotate').onclick=async ev=>{if(await ask('Invalidate the current API key?'))submit(ev.target,{Action:'rotate'})}
 if(document.documentElement.dataset.noLogin==='true'){
   $('requireLogin').parentElement.nextElementSibling.textContent='Sign-in is disabled. Anyone who can reach PlayArr has full administrator access. Set a username and password in the DSM upgrade wizard to enable sign-in.'
   $('requireLogin').parentElement.remove()
   $('saveAccess').remove()
   return
 }
 $('saveAccess').onclick=async ev=>{const open=!$('requireLogin').checked;if(!open||data.Open||await ask('Disable sign-in and allow everyone who can reach PlayArr to manage settings, files and the API key?'))submit(ev.target,{Action:'access',Open:open})}

}

const addNotices=new Map()
function watchLibraryAdd(token,title){
 if(addNotices.has(token))return
 const storageKey='playarr.scan.'+token
 try{sessionStorage.setItem(storageKey,title)}catch{}
 let tray=document.getElementById('scanNotices')
 if(!tray){
  tray=document.createElement('div');tray.id='scanNotices'
  tray.style.cssText='position:fixed;right:16px;bottom:16px;z-index:10000;max-width:min(420px,90vw);max-height:40vh;overflow:auto'
  document.body.append(tray)
 }
 const row=document.createElement('div'),label=document.createElement('span'),close=document.createElement('button')
 row.style.cssText='display:flex;align-items:center;gap:12px;padding:12px;margin-top:6px;border:1px solid #455669;border-radius:10px;background:#192532;color:#eef6ff;overflow-wrap:anywhere'
 label.setAttribute('role','status');label.textContent=title+' · Refreshing metadata…'
 close.textContent='×';close.setAttribute('aria-label','Dismiss scan notice');close.onclick=()=>row.remove()
 row.append(label,close);tray.append(row);addNotices.set(token,row)
 async function check(){
  let job
  try{job=await api('add-status',{Channel:token})}
  catch{label.textContent=title+' · Reconnecting to scan…';setTimeout(check,5000);return}
  if(!job.Done){label.textContent=title+' · Refreshing metadata…';setTimeout(check,2000);return}
  addNotices.delete(token)
  try{sessionStorage.removeItem(storageKey)}catch{}
  tray.append(row)
  if(job.Error){sync(true).catch(()=>{});label.style.color='#ffada6';label.textContent=title+' · '+job.Error;return}
  label.textContent=title+' · Metadata refreshed'
  setTimeout(()=>row.remove(),6000)
  try{await sync(true)}catch{label.textContent=title+' · Added. Refresh the library to see it.'}
 }
 setTimeout(check,750)
}
try{
 for(const k of Object.keys(sessionStorage))if(k.startsWith('playarr.scan.'))watchLibraryAdd(k.split('.').pop(),sessionStorage.getItem(k))
}catch{}

function metadataSlot(c){
 return '<div data-metadata-id="'+esc(c.ID)+'">'+metadataIndicator(c)+'</div>'
}
function metadataIndicator(c){
 if(!metadataRequests.has(c.ID)){
  if(!c.InitialScan)return ''
  if(c.InitialScan==='failed')return '<span role="status" style="color:#ffada6">Refresh failed · Retry with Refresh</span>'
 }
 return '<span class="metadataBusy" role="status">Refreshing metadata…</span>'
}
function paintMetadata(id){
 const c=channels.find(x=>x.ID===id)
 for(const slot of document.querySelectorAll('[data-metadata-id]')){
  if(slot.dataset.metadataId===id)slot.innerHTML=c?metadataIndicator(c):''
 }
}
