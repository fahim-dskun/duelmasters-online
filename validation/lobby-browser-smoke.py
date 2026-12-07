"""Real Chromium storage/UI checks against a deterministic mocked API, not live Go."""
import argparse, mimetypes, shutil
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright, expect

parser=argparse.ArgumentParser()
parser.add_argument('--bundle',type=Path,default=Path(__file__).resolve().parents[1]/'web/dist')
parser.add_argument('--chromium',default=shutil.which('chromium'))
args=parser.parse_args()
base='http://127.0.0.1:18765'
cards=[dict(uid=f'card-{i}',name=f'Card {i}',civilizations=['Fire'],manaRequirement=[],family=[],manaCost=1,set='Test',type='Creature',text='Fixture') for i in range(10)]
rows=[dict(id='solo',name='Solo host room',mode='1v1',turnTimer='default',turnDurationSeconds=90,hostAvatar='default',allowSpectators=True,allowHumansReplaceBots=True,spectatorCount=0,maxSpectators=8,playerCount=1,humanCount=1,botCount=0,maxPlayers=2,createdAt=1),dict(id='team',name='Team host room',mode='2v2',turnTimer='default',turnDurationSeconds=90,hostAvatar='default',allowSpectators=True,allowHumansReplaceBots=True,spectatorCount=0,maxSpectators=8,playerCount=1,humanCount=1,botCount=0,maxPlayers=4,createdAt=2)]
requests=[]; room_deck=[]; created=[]; errors=[]

def route_handler(route):
    global room_deck
    req=route.request; url=urlparse(req.url); path=url.path
    if url.netloc!='127.0.0.1:18765':
        route.abort(); return
    def send(data,status=200):route.fulfill(status=status,json=data)
    def view(id,own=False):
        row=next((x for x in rows+created if x['id']==id),None)
        if row is None: return None
        seats=[dict(seat=i+1,team=i if row['mode']=='1v1' else i//2,occupied=i==0,ready=i==0 and own and len(room_deck)==40,isHost=i==0,isYou=i==0 and own,username='Alice' if own and i==0 else 'Host' if i==0 else '') for i in range(row['maxPlayers'])]
        return dict(**row,public=True,spectatorRevealHands=True,started=False,spectators=[],seats=seats,yourSeat=1 if own else 0,isHost=own,isReady=own and len(room_deck)==40,yourDeck=room_deck if own else [],hasBotSeats=False,isTutorial=False)
    if path.startswith('/api/'):
        requests.append((req.method,path,req.post_data_json if req.method in ('POST','PUT') else None))
        if path=='/api/health':send(dict(status='ok',version='1.0.0-beta.1',cards=10,rooms=2,time=0));return
        if path=='/api/auth/me':send(dict(authenticated=False,authEnabled=False,dbAvailable=True));return
        if path=='/api/decks/templates':send([]);return
        if path=='/api/cards':send(cards);return
        if path=='/api/rooms' and req.method=='GET':send(rows);return
        if path=='/api/rooms' and req.method=='POST':
            body=req.post_data_json; mode=body['mode']; created.append(dict(id='created',name='Alice room',mode=mode,turnTimer=body.get('turnTimer','default'),turnDurationSeconds=90,hostAvatar=body.get('avatar','default'),allowSpectators=True,allowHumansReplaceBots=True,spectatorCount=0,maxSpectators=8,playerCount=1,humanCount=1,botCount=0,maxPlayers=2 if mode=='1v1' else 4,createdAt=3));room_deck=body.get('deck',[]);send(dict(room=view('created',True),token='fixture-token'),201);return
        if path=='/api/rooms/created/deck':room_deck=req.post_data_json['deck'];send(view('created',True));return
        if path.startswith('/api/rooms/'):
            id=path.split('/')[3]; result=view(id,id=='created');send(result or {'message':'Not found'},200 if result else 404);return
        send({'message':'Unmocked'},404);return
    file=args.bundle/path.lstrip('/')
    if not file.is_file():file=args.bundle/'index.html'
    route.fulfill(status=200,body=file.read_bytes(),content_type=mimetypes.guess_type(file)[0] or 'application/octet-stream')

with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=args.chromium,headless=True,args=['--no-sandbox'])
    for width,height in [(1440,900),(390,844),(320,568)]:
        ctx=browser.new_context(viewport={'width':width,'height':height});ctx.route('**/*',route_handler)
        page=ctx.new_page();page.on('pageerror',lambda e: errors.append(str(e)));page.goto(base);page.locator('#nickname').wait_for()
        before=len([r for r in requests if r[:2]==('GET','/api/rooms')]);expect(page.get_by_text('Enter your player name above to browse public rooms.')).to_be_visible()
        assert page.get_by_label('Public',exact=True).is_checked()
        assert not page.get_by_label('Private',exact=True).is_checked()
        assert len([r for r in requests if r[:2]==('GET','/api/rooms')])==before
        page.locator('#nickname').fill('Alice');expect(page.get_by_text('Solo host room')).to_be_visible();expect(page.get_by_text('Team host room')).to_be_visible()
        assert page.locator('.dm-public-group').count()==2
        assert page.evaluate('document.documentElement.scrollWidth === innerWidth')
        assert page.locator('link[rel=icon]').first.get_attribute('href')=='/favicon.svg?v=1'
        assert page.get_by_role('link',name='Discord').get_attribute('href')=='https://discord.gg/umEpkDB'
        footer_text=page.locator('footer').inner_text()
        assert 'Created by Dskun' in footer_text, footer_text
        assert 'Version 1.0 BETA' in footer_text, footer_text
        assert 'Shobu.io' not in footer_text and 'Original GitHub' not in footer_text, footer_text
        expect(page.get_by_text('Play vs Bot')).to_be_visible()
        expect(page.get_by_text('Tutorial Mode')).to_be_visible()
        page.reload();expect(page.locator('#nickname')).to_have_value('Alice');expect(page.get_by_text('Solo host room')).to_be_visible()
        if width==1440:
            page.get_by_role('button',name='Open Solo host room').click();expect(page.locator('#join-name')).to_have_value('Alice');page.goto(base)
            page.locator('label[for="visibility-public"]').click();expect(page.get_by_label('Public',exact=True)).to_be_checked();page.get_by_role('button',name='Create 1v1 Room').click();expect(page.get_by_role('button',name='Build deck')).to_be_visible()
            assert next(r[2] for r in reversed(requests) if r[:2]==('POST','/api/rooms'))['public'] is True
            page.get_by_role('button',name='Build deck').click();page.get_by_role('button',name='Random 40').click();expect(page.get_by_role('button',name='Save & Ready')).to_be_enabled();page.get_by_role('button',name='Save & Ready').click();expect(page.get_by_role('button',name='Change deck')).to_be_visible()
            saved=page.evaluate('JSON.parse(localStorage.getItem("dm.decks.v1"))');assert len(saved[0]['cards'])==40
            page.reload();expect(page.get_by_role('button',name='Change deck')).to_be_visible();assert page.evaluate('JSON.parse(localStorage.getItem("dm.decks.v1"))')==saved
            assert ctx.cookies()==[]
            other=browser.new_context();other.route('**/*',route_handler);p=other.new_page();p.goto(base);expect(p.locator('#nickname')).to_have_value('');assert p.evaluate('localStorage.getItem("dm.decks.v1")') is None;other.close()
        print(f'PASS Chromium lobby {width}x{height}: name gate, mode groups, private default, icon, Discord, reload, no horizontal overflow')
        ctx.close()
    assert not errors,errors
    browser.close()
print('PASS browser profile isolation and real localStorage deck persistence (mock API)')
