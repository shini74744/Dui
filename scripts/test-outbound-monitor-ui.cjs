const assert = require('node:assert/strict');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

(async () => {
    const browser = await chromium.launch({executablePath: process.env.CHROMIUM_PATH, args:['--no-sandbox']});
    try {
        for (const width of [390,1440]) {
            const base = process.env.DUI_FIXTURE_BASE;
            const context = await browser.newContext({viewport:{width,height:900}});
            await context.addCookies([...JSON.parse(process.env.DUI_FIXTURE_COOKIES), {name:'lang',value:'zh-CN',url:base+'/'}]);
            const page = await context.newPage();
            await page.goto(base+'/dui/xray#tpl-outbound');
            const button = page.getByRole('button',{name:'查看探测 · idle',exact:true});
            await button.click();
            const modal = page.locator('.ant-modal-content').filter({has:page.locator('.dui-probe-detail')});
            await modal.getByText('列表自动探测',{exact:true}).first().waitFor();
            const view = modal.locator(width < 576 ? '.dui-probe-records-mobile' : '.dui-probe-records-desktop');
            await view.getByText('成功',{exact:true}).first().waitFor();
            const box = await modal.boundingBox();
            assert(box.x >= -1 && box.x+box.width <= width+1);
            assert(await modal.evaluate(el => el.scrollWidth <= el.clientWidth+1));
            await modal.getByRole('button',{name:'刷新记录'}).click();
            assert(await page.evaluate(() => app.xraySetting===app.oldXraySetting));
            await context.close();
            console.log('PASS saved outbound detail and real history at width',width);
        }
    } finally {
        await browser.close();
    }
})().catch(err=>{console.error(err);process.exitCode=1});
