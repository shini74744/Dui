const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const read = p => fs.readFileSync(path.resolve(__dirname, '..', p), 'utf8');
const source = read('web/html/index.html');
const excerpt = (a,b) => source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)));
const modals = excerpt('<a-modal id="log-modal"', '<a-modal id="backup-modal"').replace(/{{\s*i18n\s+"([^"]+)"\s*}}/g,'$1');
const setup = excerpt('const logModal = {','const backupModal = {');
const css = ['web/assets/ant-design-vue/antd.min.css','web/assets/css/custom.min.css'].map(read).join('\n');
const libs = ['web/assets/vue/vue.min.js','web/assets/ant-design-vue/antd.min.js'].map(p=>'<script>'+read(p)+'</script>').join('');
(async()=>{
 const browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH,headless:true,args:['--no-sandbox']});
 try {
  for(const width of [320,390,1280])for(const theme of ['light','dark']){
   const page=await browser.newPage({viewport:{width,height:850}});
   const errors=[];page.on('pageerror',e=>errors.push(e.message));
   await page.setContent('<meta name="viewport" content="width=device-width, initial-scale=1"><style>'+css+'</style>'+libs+'<main id="app">'+modals+'</main><script>'+setup+
    ';window.fixture=new Vue({el:"#app",data:{logModal,xraylogModal,themeSwitcher:{currentTheme:"'+theme+'"}},methods:{openLogs(){},openXrayLogs(){}}});</script>');
   for(const name of ['logModal','xraylogModal']){
    const msg='service <region> - next & details '+ 'X'.repeat(120);
    await page.evaluate(({name,msg})=>fixture[name].show([name==='logModal'?'2026/11/29 09:00:00 WARNING - '+msg:msg+' p']),{name,msg});
    const modal=page.locator('.ant-modal:visible').last();
    await modal.getByText(msg,{exact:true}).waitFor();
    assert.equal(await modal.locator('region').count(),0);
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1),false);
    await page.evaluate(name=>fixture[name].hide(),name);
    await page.waitForSelector('.ant-modal:visible',{state:'hidden'});
   }
   assert.deepEqual(errors,[]);await page.close();
  }
  console.log('log dialogs: six desktop/mobile/theme combinations passed');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
