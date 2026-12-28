// drives real mouse input, side buttons and wheels included, through the browser's own input channel
const {chromium}=require('playwright');
(async()=>{
 const b=await chromium.launch({executablePath:process.env.CHROME||'/usr/bin/google-chrome',args:['--no-sandbox','--proxy-bypass-list=<-loopback>;127.0.0.1']});
 const p=await b.newPage({viewport:{width:1920,height:1080}});const errs=[];p.on('pageerror',e=>errs.push(e.message+' '+(e.stack||'').split('\n')[1]));
 await p.context().addCookies([{name:'lookylook47811',value:process.env.SESSION,domain:'127.0.0.1',path:'/'}]);await p.goto('http://127.0.0.1:47811/');await p.waitForTimeout(3500);
 const c=await p.context().newCDPSession(p),r=await p.locator('#plot').boundingBox(),cx=r.x+r.width/2,cy=r.y+200;
 const st=()=>p.evaluate(()=>({live:S.live,span:Math.round(S.span),w:Math.round((S.view[1]-S.view[0])/1000),end:Math.round((S.last.t-S.view[1])/1000),pin:!!S.pin,sel:S.sel?Math.round((S.sel[1]-S.sel[0])/1000):0,look:S.look,page:S.page,open:!!S.open}));
 const side=async n=>{for(const type of ['mousePressed','mouseReleased'])await c.send('Input.dispatchMouseEvent',{type,x:cx,y:cy,button:n,buttons:0,clickCount:1});await p.waitForTimeout(900)};
 const log=async n=>console.log(n.padEnd(34),JSON.stringify(await st()));
 const wheel=async(dx,dy,n=1,x=cx)=>{await p.mouse.move(x,cy);for(let i=0;i<n;i++){await p.mouse.wheel(dx,dy);await p.waitForTimeout(16)}await p.waitForTimeout(800)};
 await log('start');await wheel(0,-100,3);await log('wheel up x3 in the middle');await wheel(-20,0,20);await log('thumb wheel left x20');await wheel(20,0,8);await log('thumb wheel right x8');
 await side('back');await log('back');await side('back');await log('back');await side('back');await log('back');await side('forward');await log('forward');
 await wheel(30,0,60);await log('thumb wheel right to the end');
 await p.mouse.move(cx-200,cy);await p.mouse.down();await p.mouse.move(cx,cy+10,{steps:5});await p.mouse.up();await p.waitForTimeout(900);await log('drag select');
 await p.click('#nav a[data-page=programs]');await p.waitForTimeout(900);await log('Programs page');await side('back');await log('back to the board');
 await p.mouse.move(cx,cy+100);await p.mouse.down({button:'middle'});await p.mouse.move(cx+300,cy+100,{steps:8});await p.mouse.up({button:'middle'});await p.waitForTimeout(900);await log('hold wheel, pull right');
 await p.mouse.click(cx,cy+100,{button:'middle'});await p.waitForTimeout(900);await log('click the wheel');
 await p.keyboard.press('3');await p.waitForTimeout(600);await wheel(-25,0,10);await log('flow: thumb wheel left x10');await p.keyboard.press('Space');await p.waitForTimeout(600);await log('space');
 await p.keyboard.press('1');await p.waitForTimeout(300);await p.keyboard.press('l');await p.waitForTimeout(900);await log('L: previous lag');await p.keyboard.press('Escape');await p.waitForTimeout(500);await log('Esc');
 console.log(errs.join('\n')||'no errors');await b.close();
})();
