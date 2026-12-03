from playwright.sync_api import sync_playwright
from pathlib import Path
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from functools import partial
import threading, json, copy, re, sys, time
import argparse, tempfile, shutil, os
parser=argparse.ArgumentParser()
parser.add_argument('--bundle', type=Path, default=Path(__file__).resolve().parent/'arena-harness-dist')
parser.add_argument('--chromium', default=shutil.which('chromium') or shutil.which('chrome'))
parser.add_argument('--screenshots', type=Path, default=Path(tempfile.mkdtemp(prefix='dm-arena-')))
args=parser.parse_args()
root=args.bundle

def read_single_asset(extension):
 assets=sorted((root/'assets').glob(f'*.{extension}'))
 if len(assets)!=1:
  parser.error(f'Expected exactly one .{extension} file in {root / "assets"}, found {len(assets)}. Rebuild with web/vite.smoke.config.ts.')
 return assets[0].read_text(encoding='utf-8')

css=read_single_asset('css')
js=read_single_asset('js')
args.screenshots.mkdir(parents=True,exist_ok=True)
def card(i, flags=2):return dict(virtualId=f'c{i}',uid=f'dm01-{i}',name=f'Creature {i}',civilization='water',flags=flags)
def player(name, offset, hand=False):return dict(username=name,color='#77aaff',deck=28,handCount=5,hand=[card(offset+i) for i in range(5)] if hand else [],shieldzone=[dict(virtualId=f's{offset+i}',uid='backside',flags=0) for i in range(5)],shieldMap={f's{offset+i}':i+1 for i in range(5)},manazone=[card(offset+10+i,1 if i%2==0 else 0) for i in range(5)],graveyard=[card(offset+20)],playzone=[card(offset+30+i,4 if i==0 else 1) for i in range(3)])
state=dict(myTurn=True,hasAddedManaThisRound=False,hasAttackedThisRound=False,canChargeManaThisRound=True,me=player('Astra',100,True),opponent=player('Orion',200),teammate=player('Nova',300),otherOpponent=player('Vega',400),spectator=False,teamDuel=True,teamIndex=0,seat=1,activeSeat=1,activeUsername='Astra')
room=dict(id='TEST',name='Test arena',started=True,matchId='match',seats=[],playerCount=4,yourSeat=1,isHost=True,createdAt=0)
# deterministic fixture art, no real external image needed for layout tests
svg='''<svg xmlns="http://www.w3.org/2000/svg" width="180" height="252" viewBox="0 0 180 252"><rect width="180" height="252" rx="10" fill="#263f62" stroke="#a8d3e4" stroke-width="5"/><rect x="12" y="12" width="156" height="29" rx="5" fill="#b4cbe2"/><path d="M90 48 150 122 90 172 30 122Z" fill="#5ba5ac" stroke="#b4e9d8" stroke-width="4"/><rect x="15" y="181" width="150" height="54" rx="4" fill="#e0d9c6"/><path d="M29 196h122m-122 11h110m-110 11h99" stroke="#788899" stroke-width="3"/></svg>'''

def check(cond,msg):
 if not cond: raise AssertionError(msg)
 print('PASS',msg)
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path=args.chromium,headless=True,args=['--no-sandbox','--autoplay-policy=no-user-gesture-required'])
 for w,h,touch in [(1440,900,False),(390,844,True),(320,568,True),(844,390,True)]:
  page=browser.new_page(viewport={'width':w,'height':h},has_touch=touch,is_mobile=touch,device_scale_factor=1)
  errors=[];sent=[];socket=[]
  page.on('pageerror',lambda e:errors.append(str(e)))
  page.set_content('<meta name="viewport" content="width=device-width, initial-scale=1"><div id="root"></div>')
  page.add_style_tag(content=css)
  # This is an isolated fixture: all networking is in-memory and no external site is visited.
  page.evaluate("""({state,svg}) => {
    window.__messages=[];window.__fixtures=[];
    window.WebSocket=class { static OPEN=1;static CLOSING=2;readyState=0;constructor(){window.__fixtures.push(this);queueMicrotask(()=>{this.readyState=1;this.onopen?.()})}send(text){const d=JSON.parse(text);window.__messages.push(d);if(d.header==='join_match')queueMicrotask(()=>this.onmessage?.({data:JSON.stringify({header:'state_update',state})}))}close(){this.readyState=3;this.onclose?.()}};
    window.__send=(d)=>window.__fixtures.at(-1).onmessage({data:JSON.stringify(d)});
    const img='data:image/svg+xml,'+encodeURIComponent(svg);
    const desc=Object.getOwnPropertyDescriptor(HTMLImageElement.prototype,'src');
    Object.defineProperty(HTMLImageElement.prototype,'src',{...desc,set(v){desc.set.call(this,String(v).startsWith('https://scans.shobu.io/')?img:v)}});
    const orig=HTMLImageElement.prototype.setAttribute;
    HTMLImageElement.prototype.setAttribute=function(n,v){return orig.call(this,n,n==='src'&&String(v).startsWith('https://scans.shobu.io/')?img:v)};
  }""",{'state':state,'svg':svg})
  page.add_script_tag(content=js)
  page.locator('.dm-arena').wait_for(timeout=10000)
  page.set_default_timeout(6000)
  page.wait_for_timeout(200)
  def send(data):page.evaluate('d=>window.__send(d)',data)
  def messages():return page.evaluate('window.__messages')
  # Inject the pre-duel opening screen and check actual accessible controls.
  now=int(time.time()*1000)
  opening=dict(header='opening',phase='nominate',round=1,deadline=now+10000,serverNow=now,teamDuel=True,seat=1,players={'1':'Astra','2':'Nova','3':'Orion','4':'Vega'},representatives=[0,0],vote=0,pick='',locked=[False,False],result=['',''],winner=-1,starter='')
  send(opening);page.locator('.dm-opening').wait_for()
  page.get_by_role('button',name='Nova Teammate').click()
  check(any(d.get('header')=='opening_choice' and d.get('vote')==2 for d in messages()),f'{w}x{h} nomination sends correct seat')
  opening.update(phase='choose',representatives=[1,3],vote=2)
  send(opening);page.get_by_role('button',name='Rock',exact=True).wait_for()
  check(page.evaluate('document.documentElement.scrollWidth === innerWidth'),f'{w}x{h} opening fits viewport')
  page.screenshot(path=str(args.screenshots/f'opening-{w}x{h}.png'))
  page.get_by_role('button',name='Rock',exact=True).click()
  check(any(d.get('header')=='opening_choice' and d.get('pick')=='rock' for d in messages()),f'{w}x{h} rock sends correct round')
  opening.update(pick='rock',locked=[True,False]);send(opening)
  check(page.get_by_role('button',name='Rock',exact=True).is_disabled(),f'{w}x{h} locked move disabled')
  opening.update(phase='reveal',result=['rock','scissors'],winner=0,starter='Astra');send(opening)
  page.get_by_text('Astra goes first!').wait_for()
  send({'header':'opening_done'})
  timed_state=copy.deepcopy(state);timed_state.update(turnId=1,serverNow=now,turnDeadline=now+60000)
  send({'header':'state_update','state':timed_state});page.locator('.dm-turn-clock').wait_for()
  check(page.locator('.dm-turn-clock').is_visible(),f'{w}x{h} turn clock visible')
  check(page.locator('.dm-arena').evaluate("el => getComputedStyle(el).getPropertyValue('--dm-surface').trim()")!='',f'{w}x{h} battle stylesheet loaded')
  check(page.locator('.dm-zone').count()==7,f'{w}x{h} seven zones rendered')
  check(page.evaluate('document.documentElement.scrollWidth === innerWidth'),f'{w}x{h} no horizontal page overflow')
  check(page.locator('.dm-effect-notice').count()==0,f'{w}x{h} no effects on first snapshot')
  page.screenshot(path=str(args.screenshots/f'dm-{w}x{h}.png'))
  if touch: page.locator('[data-dropzone=hand] img').first.tap()
  else: page.locator('[data-dropzone=hand] img').first.click()
  page.get_by_role('button',name='Play',exact=True).wait_for()
  check(page.get_by_role('button',name='Play',exact=True).is_enabled(),f'{w}x{h} card selection enables Play')
  page.get_by_role('button',name='Inspect selected card').click();page.get_by_role('button',name='Close Preview').click()
  page.get_by_role('button',name='Play',exact=True).click();page.wait_for_timeout(50);check(any(d['header']=='add_to_playzone' and d['virtualId']=='c100' for d in messages()),f'{w}x{h} Play emits correct websocket action')
  # Unconfirmed action must not animate. Send server snapshot only after assertion.
  check(page.locator('.dm-effect-notice').count()==0,f'{w}x{h} no optimistic effect')
  next_state=copy.deepcopy(state);next_state['me']['playzone'].append(next_state['me']['hand'].pop(0));next_state['me']['handCount']-=1
  send({'header':'state_update','state':next_state});page.locator('.dm-card-summon').wait_for();check(page.locator('.dm-effect-summon').count()==1,f'{w}x{h} summon effect')
  next_state['me']['manazone'].append(next_state['me']['hand'].pop(0));next_state['me']['handCount']-=1
  send({'header':'state_update','state':next_state});page.locator('.dm-card-mana').wait_for();page.locator('.dm-zone-fx-mana').wait_for();check(page.locator('.dm-effect-mana').count()==1,f'{w}x{h} mana effect')
  send({'header':'chat','sender':'Server_3','message':'Orion casted the spell Test Spell','color':'#ccc'});page.locator('.dm-zone-fx-spell').wait_for();check(page.locator('.dm-effect-spell').count()==1,f'{w}x{h} spell effect')
  dying=next_state['opponent']['playzone'].pop(0);next_state['opponent']['graveyard'].append(dying);send({'header':'state_update','state':next_state});page.locator('.dm-zone-fx-death').wait_for();check(page.locator('.dm-effect-death').count()==1,f'{w}x{h} death effect')
  page.get_by_role('button',name='Mute battle sounds').click();check(page.get_by_role('button',name='Unmute battle sounds').get_attribute('aria-pressed')=='true',f'{w}x{h} sound toggle')
  page.locator('.dm-enemy-switch').get_by_role('button',name='Vega').click();check(page.locator('.dm-player-enemy strong').inner_text()=='Vega',f'{w}x{h} switch enemy')
  page.get_by_role('button',name="Inspect Vega's graveyard (1)").click();page.get_by_role('button',name='Close Preview',exact=True).click()
  if w<1200:
   page.get_by_role('button',name='Open chat').click();check(page.locator('.dm-drawer-open').count()==1,f'{w}x{h} chat opens');page.get_by_role('button',name='Close chat').click()
  page.get_by_role('button',name='End turn',exact=True).click();page.wait_for_timeout(50);check(any(d['header']=='end_turn' for d in messages()),f'{w}x{h} End turn sends action')
  check(not errors,f'{w}x{h} no page errors: {errors}')
  page.close()
 browser.close()

