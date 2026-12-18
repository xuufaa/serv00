const i18n = {
  'zh-CN': {pageTitle:'刘旭发 - 个人主页',name:'刘旭发',subtitle:'法律人 / 博客作者',intro:'保持简单、稳定与纯粹，记录文字、思考与个人工具。',
    bgmText:'♪ 背景音乐：《我在那一角落患过伤风》 - 冯曦妤',mvLabel:'MV',audioFallback:'您的浏览器不支持音频播放。',projectsTitle:'站外与项目',blogLabel:'法律博客：',
    githubLabel:'GitHub：',updatesTitle:'更新记录',updatePrefix:'个人极简主页在 ',updateSuffix:'正式上线。',
    contactTitle:'联系方式',emailLabel:'电子邮箱：',wechatLabel:'微信公众号：',wechatName:'太爱自由',guestbookTip:'访客留言',
    guestbookLink:'→ 前往留言板',footerText:'© 2026 刘旭发 · 个人网站 · 托管于 ',guestbookTitle:'留言板',backHome:'返回主页',replyQuestion:'提交后是否需要回复？'},
  'zh-TW': {pageTitle:'劉旭發 - 個人主頁',name:'劉旭發',subtitle:'法律人 / 部落格作者',intro:'保持簡單、穩定與純粹，記錄文字、思考與個人工具。',
    bgmText:'♪ 背景音樂：《我在那一角落患過傷風》 - 馮曦妤',mvLabel:'MV',audioFallback:'您的瀏覽器不支援音訊播放。',projectsTitle:'站外與專案',blogLabel:'法律部落格：',
    githubLabel:'GitHub：',updatesTitle:'更新記錄',updatePrefix:'個人極簡主頁在 ',updateSuffix:'正式上線。',
    contactTitle:'聯絡方式',emailLabel:'電子信箱：',wechatLabel:'微信公眾號：',wechatName:'太愛自由',guestbookTip:'訪客留言',
    guestbookLink:'→ 前往留言板',footerText:'© 2026 劉旭發 · 個人網站 · 託管於 ',guestbookTitle:'留言板',backHome:'返回主頁',replyQuestion:'提交後是否需要回覆？'},
  'en': {pageTitle:'Xufa Liu - Personal Homepage',name:'Xufa Liu',subtitle:'Legal Professional / Blogger',intro:'Keeping things simple, stable, and pure. Documenting writing, thoughts, and personal tools.',
    bgmText:'♪ BGM: "Darling" - Fiona Fung',mvLabel:'MV',audioFallback:'Your browser does not support the audio element.',projectsTitle:'Links & Projects',blogLabel:'Law Blog:',
    githubLabel:'GitHub:',updatesTitle:'Updates',updatePrefix:'Minimalist personal homepage launched on ',updateSuffix:'',
    contactTitle:'Contact',emailLabel:'Email:',wechatLabel:'WeChat Official Account:',wechatName:'太爱自由',guestbookTip:'Visitor Notes',
    guestbookLink:'→ Open Guestbook',footerText:'© 2026 Xufa Liu · Personal Website · Hosted on ',guestbookTitle:'Guestbook',backHome:'Back to Home',replyQuestion:'Do you need a reply?'}
};
const basePath=(document.body?.dataset.basePath||'').replace(/\/$/,'');
const appPath=path=>`${basePath}${path}`;
let lang='zh-CN';
try{if(localStorage.getItem('site-lang')&&i18n[localStorage.getItem('site-lang')])lang=localStorage.getItem('site-lang')}catch(e){}
function setLang(next){
  lang=i18n[next]?next:'zh-CN';document.documentElement.lang=lang;
  const dict=i18n[lang];if(document.querySelector('.header-top'))document.title=dict.pageTitle;
  document.querySelectorAll('[data-i18n]').forEach(el=>{const key=el.dataset.i18n;if(dict[key])el.textContent=dict[key]});
  document.querySelectorAll('[data-lang]').forEach(el=>el.classList.toggle('active',el.dataset.lang===lang));
  try{localStorage.setItem('site-lang',lang)}catch(e){}
}
document.querySelectorAll('[data-lang]').forEach(el=>el.addEventListener('click',()=>setLang(el.dataset.lang)));setLang(lang);
const bgm=document.getElementById('bgm');if(bgm){bgm.loop=false;document.getElementById('mv-link').addEventListener('click',()=>bgm.pause())}
const escapeHtml=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

const guestForm=document.getElementById('guestbook-form');
if(guestForm){
  guestForm.querySelectorAll('input[name=need_reply]').forEach(r=>r.addEventListener('change',()=>{document.getElementById('account-fields').hidden=r.value==='no'}));
  guestForm.addEventListener('submit',async e=>{
    e.preventDefault();const fd=new FormData(guestForm);const need=fd.get('need_reply')==='yes';
    const status=document.getElementById('submit-status');status.textContent='提交中...';
    const body={title:fd.get('title'),nickname:fd.get('nickname'),content:fd.get('content'),email:fd.get('email')||'',lang,need_reply:need,
      username:need?fd.get('username'):'',password:need?fd.get('password'):''};
    try{
      const res=await fetch(appPath('/api/threads'),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const data=await res.json();
      if(!res.ok||!data.ok){status.textContent=data.suggested_username?`${data.error||'提交失败'}，可试试：${data.suggested_username}`:(data.error||'提交失败');return}
      guestForm.hidden=true;
      if(data.credentials){
        document.getElementById('credentials').hidden=false;document.getElementById('cred-user').value=data.credentials.username;document.getElementById('cred-pass').value=data.credentials.password;
      }else{
        status.textContent='留言已提交。此留言不需要回复，提交后不创建可登录账户，也无法凭留言信息再次查询。';guestForm.hidden=false;
      }
    }catch(err){status.textContent='网络异常，请稍后重试'}
  });
  document.getElementById('toggle-cred')?.addEventListener('click',()=>{
    const input=document.getElementById('cred-pass');const show=input.type==='password';input.type=show?'text':'password';document.getElementById('toggle-cred').textContent=show?'隐藏':'显示';
  });
  document.getElementById('copy-cred')?.addEventListener('click',async()=>{
    const text=document.getElementById('cred-user').value+'\n'+document.getElementById('cred-pass').value;
    const btn=document.getElementById('copy-cred');
    try{
      if(!navigator.clipboard)throw new Error('Clipboard unavailable');
      await navigator.clipboard.writeText(text);btn.textContent='已复制';
    }catch(err){
      btn.textContent='请手动复制';document.getElementById('submit-status').textContent='浏览器未允许剪贴板访问，请手动复制账号和密码。';
    }
  });
  document.getElementById('generate-password')?.addEventListener('click',()=>{
    const alphabet='ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%';
    const password=[];const bytes=new Uint8Array(16);
    while(password.length<16){
      crypto.getRandomValues(bytes);
      for(const value of bytes){
        if(value<Math.floor(256/alphabet.length)*alphabet.length){
          password.push(alphabet[value%alphabet.length]);
          if(password.length===16)break;
        }
      }
    }
    guestForm.elements.password.value=password.join('');
    guestForm.elements.password.type='text';
  });
}

const loginForm=document.getElementById('login-form');
if(loginForm){
  const pass=loginForm.elements.password;
  document.getElementById('toggle-login-pass').addEventListener('click',()=>{const show=pass.type==='password';pass.type=show?'text':'password';document.getElementById('toggle-login-pass').textContent=show?'隐藏':'显示'});
  loginForm.addEventListener('submit',async e=>{
    e.preventDefault();const status=document.getElementById('login-status');status.textContent='正在登录...';
    try{
      const res=await fetch(appPath('/api/login'),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:loginForm.elements.username.value.trim(),password:pass.value})});
      const data=await res.json();if(!res.ok||!data.ok){status.textContent=data.error||'账号或密码错误';return}
      const mine=await fetch(appPath('/api/me'),{credentials:'same-origin'});const mineData=await mine.json();
      if(!mine.ok){status.textContent=mineData.error||'读取失败';return}
      loginForm.hidden=true;const panel=document.getElementById('reply-results');panel.hidden=false;
      panel.innerHTML=(mineData.threads||[]).map(t=>`<article class="card"><h2>${escapeHtml(t.title)}</h2><p>${escapeHtml(t.content)}</p>${t.reply_content?`<div class="reply"><strong>后台回复：</strong><br>${escapeHtml(t.reply_content)}</div>`:'<p>已提交，暂无回复。</p>'}</article>`).join('')||'<p>该账号名下暂无关联的私密留言。</p>';
    }catch(err){status.textContent='网络异常，请稍后重试'}
  });
}

const loadAdmin=document.getElementById('load-admin');
if(loadAdmin){
  loadAdmin.addEventListener('click',loadAdminThreads);
}
async function loadAdminThreads(){
  const key=document.getElementById('admin-key').value.trim();const status=document.getElementById('admin-status');
  if(!key){status.textContent='请输入 ADMIN_KEY';return}
  const res=await fetch(appPath('/api/admin/threads'),{headers:{'X-Admin-Key':key}});const data=await res.json();
  if(!res.ok||!data.ok){status.textContent=data.error||'加载失败';return}
  status.textContent=`共 ${data.threads.length} 条留言`;
  document.getElementById('admin-list').innerHTML=data.threads.map(t=>`<article class="card"><div>${escapeHtml(t.nickname)} · ${escapeHtml(t.thread_id)} · ${escapeHtml(t.account_username)}</div><h2>${escapeHtml(t.title)}</h2><p>${escapeHtml(t.content)}</p>${t.need_reply?`<textarea id="reply-${escapeHtml(t.thread_id)}" rows="3">${escapeHtml(t.reply_content||'')}</textarea><button type="button" onclick="saveReply('${escapeHtml(t.thread_id)}')">保存回复</button>`:'<p>不需要回复</p>'}</article>`).join('');
}
async function saveReply(threadId){
  const key=document.getElementById('admin-key').value.trim();
  const el=document.getElementById('reply-'+threadId);const res=await fetch(appPath('/api/admin/threads/'+encodeURIComponent(threadId)+'/reply'),{method:'PATCH',headers:{'Content-Type':'application/json','X-Admin-Key':key},body:JSON.stringify({reply_content:el.value})});
  const data=await res.json();el.nextSibling.textContent=res.ok&&data.ok?' 已保存':' 保存失败';
}
