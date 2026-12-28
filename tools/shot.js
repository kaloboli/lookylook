const {chromium}=require('playwright');
(async()=>{
 const [,,url,out,w='1920',h='1080',...acts]=process.argv;
 const b=await chromium.launch({executablePath:process.env.CHROME||'/usr/bin/google-chrome',args:['--no-sandbox','--proxy-bypass-list=<-loopback>;127.0.0.1']});
 const p=await b.newPage({viewport:{width:+w,height:+h}});
 const errs=[];p.on('pageerror',e=>errs.push('PAGEERR '+e.message+' '+(e.stack||'').split('\n')[1]));p.on('console',m=>{if(m.type()==='error')errs.push('CONSOLE '+m.text())});
 await p.context().addCookies([{name:'lookylook47811',value:process.env.SESSION||'x',domain:'127.0.0.1',path:'/'}]);p.on('response',r=>{if(r.status()>=400)errs.push(r.status()+' '+r.url())});await p.goto(url);await p.waitForSelector('#labels .lane',{timeout:9000}).catch(()=>{});await p.waitForTimeout(3500);
 let n=0;for(const a of acts){const [k,...r]=a.split('=');const v=r.join('=');
  if(k==='click')await p.click(v,{timeout:4000}).catch(e=>errs.push('ACT '+a+' '+e.message.split('\n')[0]));
  if(k==='hover')await p.hover(v,{timeout:4000}).catch(e=>errs.push('ACT '+a+' '+e.message.split('\n')[0]));
  if(k==='wait')await p.waitForTimeout(+v);
  if(k==='key')await p.keyboard.press(v);
  if(k==='eval')console.log(JSON.stringify(await p.evaluate(v)));
  if(k==='at'){const [x,y]=v.split(',');const r=await p.locator('#plot').boundingBox();await p.mouse.move(r.x+r.width*x,r.y+r.height*y);}
  if(k==='tap'){const [x,y]=v.split(',');const r=await p.locator('#plot').boundingBox();await p.mouse.click(r.x+r.width*x,r.y+r.height*y);}
  if(k==='drag'){const [x,x2]=v.split(',');const r=await p.locator('#plot').boundingBox();await p.mouse.move(r.x+r.width*x,r.y+90);await p.mouse.down();await p.mouse.move(r.x+r.width*x2,r.y+120,{steps:6});await p.mouse.up();}
  if(k==='shot')await p.screenshot({path:v});
 }
 await p.screenshot({path:out});console.log(errs.join('\n')||'no errors');await b.close();
})();
