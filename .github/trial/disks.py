# 在真 Windows 的真窗口里点一遍别的盘：两个虚拟硬盘，一个 NTFS（像一块装游戏和素材的 D 盘），一个 exFAT（记不了，要说清楚为什么）
import base64, json, os, subprocess, sys, time, urllib.request
from playwright.sync_api import sync_playwright

sys.stdout.reconfigure(encoding='utf-8')
EXE, IMG, IMG2 = r'C:\cbill-try\cbill.exe', r'C:\cbill-try\d.vhdx', r'C:\cbill-try\x.vhdx'
V = 'D' if not os.path.exists('D:\\') else 'V'
bad = []


def ok(c, s):
    print(('[通过] ' if c else '[没通过] ') + s, flush=True)
    if not c: bad.append(s)


def shot(pg, name):
    b = base64.b64encode(pg.screenshot(type='jpeg', quality=80)).decode()
    print('<<<' + name); print('\n'.join(b[i:i + 4000] for i in range(0, len(b), 4000))); print('>>>', flush=True)


def diskpart(*l):
    open(r'C:\cbill-try\dp.txt', 'w', encoding='mbcs').write('\n'.join(l) + '\n')
    r = subprocess.run(['diskpart', '/s', r'C:\cbill-try\dp.txt'], capture_output=True)
    if r.returncode: print(r.stdout.decode('mbcs', 'replace'))


def put(p, mb, days=0):
    p = f'{V}:\\{p}'; os.makedirs(os.path.dirname(p), exist_ok=True)
    subprocess.run(['fsutil', 'file', 'createnew', p, str(mb << 20)], capture_output=True)
    if days: t = time.time() - days * 86400; os.utime(p, (t, t))


def window(p):
    subprocess.Popen([EXE])
    for _ in range(100):
        time.sleep(2)
        try: tabs = [x['url'] for x in json.load(urllib.request.urlopen('http://127.0.0.1:9333/json', timeout=2))]
        except OSError: continue
        if any(x.startswith('http://127.0.0.1') for x in tabs): break
    time.sleep(3)
    b = p.chromium.connect_over_cdp('http://127.0.0.1:9333')
    l = [x for x in b.contexts[0].pages if x.url.startswith('http://127.0.0.1')]
    l[0].on('pageerror', lambda e: ok(False, f'页面报错：{e}'))
    wait(l[0], "typeof S!=='undefined'&&!!S&&S.phase==='run'", 300)
    return l[0]


def wait(pg, js, most=60):
    for i in range(most * 2):
        if pg.evaluate(f'!!({js})'): return i / 2
        pg.wait_for_timeout(500)
    print('没等到：', js); return None


flat = lambda t: ''.join(t.split()) # 地图块上的字会折行


def system_on_map(pg):
    if 'Windows系统本体' in flat(pg.inner_text('#map')):
        return True
    # 地图会随剩余空间和文字宽度重新排版。被合并时要能点开分组，在侧栏里找到同一项。
    i = pg.evaluate("plan?.cells.findIndex(({c}) => c.i.rest?.some(p => p.what === 'Windows 系统本体')) ?? -1")
    if i < 0:
        return False
    pg.locator('#map .cell').nth(i).click()
    print('切回 C 盘后在分组中核对系统本体')
    return 'Windows系统本体' in flat(pg.inner_text('#homeSide'))


def mem():
    out = subprocess.run(['powershell', '-NoProfile', '-Command', "(Get-Process cbill | Where-Object MainWindowHandle -eq 0 | ForEach-Object { [math]::Round($_.PrivateMemorySize64/1MB,1) }) -join ' '"], capture_output=True, text=True).stdout.strip()
    return out + ' MB'


diskpart(f'create vdisk file="{IMG}" maximum=307200 type=expandable', 'attach vdisk', 'create partition primary', 'format fs=ntfs label="Games" quick', f'assign letter={V}')
diskpart(f'create vdisk file="{IMG2}" maximum=4096 type=expandable', 'attach vdisk', 'create partition primary', 'format fs=exfat label="Camera" quick', 'assign letter=X')
for x in [(r'SteamLibrary\steamapps\common\Cyberpunk 2077\a.archive', 61800), (r'SteamLibrary\steamapps\common\ELDEN RING\Game\a.bdt', 44200), (r'WeGameApps\英雄联盟\Game\a.wad', 26800), (r'Hearthstone\Data\a.unity3d', 9800),
          (r'照片\2023\春节.zip', 14200, 700), (r'照片\2024\西北.zip', 9700, 420), (r'视频素材\第一机位.mp4', 9900, 500), (r'视频素材\第二机位.mp4', 7300, 500), (r'迅雷下载\DaVinci_Resolve_Setup.exe', 2900, 200), (r'迅雷下载\纪录片.mkv', 8100, 30),
          (r'BaiduNetdiskDownload\资料.zip', 5600, 300), (r'WeChat Files\wxid_test\FileStorage\a.dat', 13400), (r'模型\qwen3-8b.gguf', 8600), (r'Program Files\Blackmagic Design\DaVinci Resolve\Resolve.exe', 6100), ('旧电影.mkv', 1500, 800)]:
    put(*x)

try:
    with sync_playwright() as p:
        pg = window(p)
        pg.evaluate("call('/api/met',{}).then(()=>location.reload())"); pg.wait_for_timeout(6000)
        l = pg.evaluate('S.disks'); print(json.dumps(l, ensure_ascii=False)); m0 = mem()
        ok(any(d['v'] == V and not d['on'] and not d.get('why') for d in l), f'左下角列出了 {V} 盘，还没记')
        ok(any(d['v'] == 'X' and 'exFAT' in d.get('why', '') for d in l), 'exFAT 的盘说清了为什么记不了')
        shot(pg, '两个盘')
        pg.click(f'#gauge .dk:has-text("{V} 盘")'); pg.wait_for_timeout(2500)
        ok('还没开始记' in pg.inner_text('#start'), '第一次点到它，先说明，再给按钮'); shot(pg, '第一次点D盘')
        pg.click('#start .btn'); n = wait(pg, "S.phase==='run'&&disk!=='C'", 90)
        ok(n is not None, f'开始记 {V} 盘，{n} 秒清点完'); pg.wait_for_timeout(4000)
        t = flat(pg.inner_text('#map')); ok(all(x in t for x in ['Cyberpunk2077', 'ELDENRING', '英雄联盟', '照片', '视频素材', '微信的聊天记录']) and '还没认出来' not in pg.inner_text('#keys'), '地图上每个游戏、每个自己起名的文件夹都写着名字')
        ok(f'{V} 盘还剩' in pg.inner_text('#say'), pg.inner_text('#say')); shot(pg, 'D盘总览')
        put(r'视频素材\刚拍的.mp4', 700); n = wait(pg, "S.events.some(e=>e.what==='视频素材')", 40)
        ok(n is not None, f'刚写进去 700 MB，{n} 秒后出现在“刚刚发生”'); print(pg.inner_text('#homeSide'))
        pg.click('#rail >> text=账单'); pg.wait_for_timeout(1500); ok('视频素材' in pg.inner_text('#billList'), '账单是这个盘的')
        pg.click('#rail >> text=文件'); wait(pg, "F.data&&!F.data.busy", 60); pg.wait_for_timeout(800); shot(pg, 'D盘文件页')
        ok(pg.evaluate("F.data.items.some(x=>x.name==='SteamLibrary')&&F.path") == f'{V}:\\', '文件页从这个盘的最外层开始')
        pg.dblclick('#fileList .row:has-text("视频素材")'); wait(pg, "F.data&&F.path.endsWith('视频素材')&&!F.data.busy", 30)
        pg.click('#fileList .row:has-text("刚拍的")', position={'x': 60, 'y': 20}); pg.wait_for_timeout(400); pg.click('#fileSide >> text=删除'); pg.wait_for_timeout(500); pg.click('.dlg .btn.main'); pg.wait_for_timeout(5000)
        ok(not os.path.exists(f'{V}:\\视频素材\\刚拍的.mp4'), '在窗口里删掉了'); pg.click('#toast >> text=撤销'); pg.wait_for_timeout(5000)
        ok(os.path.exists(f'{V}:\\视频素材\\刚拍的.mp4'), '点撤销放回来了')
        pg.evaluate(f"F.open('{V}:\\\\SteamLibrary\\\\steamapps\\\\common')"); pg.wait_for_timeout(2500); pg.click('#fileList .row:has-text("ELDEN RING")', position={'x': 60, 'y': 20}); pg.wait_for_timeout(500)
        print(pg.inner_text('#fileSide')); shot(pg, 'D盘的游戏')
        pg.click('#rail >> text=清理'); wait(pg, "C.finds&&!C.busy&&C.rules", 100); pg.wait_for_timeout(800); t = pg.inner_text('#clean'); print(t)
        ok('安装包' in t and '一年多没动过的大文件' in t, '清理页找的是这个盘上的'); shot(pg, 'D盘清理页')
        pg.click('#gauge .dk:has-text("X 盘")'); pg.wait_for_timeout(2500); ok('exFAT' in pg.inner_text('#start'), '点 exFAT 的盘，说明为什么记不了'); shot(pg, '记不了的盘')
        pg.click('#gauge .dk:has-text("C 盘")'); pg.click('#rail >> text=总览')
        ready = wait(pg, "disk==='C' && page==='home' && S.phase==='run' && document.querySelector('#say').innerText.includes('C 盘还剩')", 30)
        ok(ready is not None and pg.is_hidden('#start') and pg.is_visible('#map'), '切回 C 盘，显示 C 盘总览并关闭其他盘的提示')
        ok(ready is not None and system_on_map(pg), '从 C 盘地图能找到 Windows 系统本体')
        shot(pg, '切回C盘')
        pg.click('#rail >> text=设置'); pg.wait_for_timeout(1500); pg.evaluate("document.querySelector('#diskBox').scrollIntoView()"); shot(pg, '设置里的盘'); print(pg.inner_text('#diskBox'))
        print('内存：没记之前', m0, '，记了以后', mem())
        pg.evaluate("call('/api/lang',{Lang:'en'}).then(()=>location.reload())"); pg.wait_for_timeout(6000); pg.click(f'#gauge .dk:has-text("Drive {V}")'); pg.wait_for_timeout(5000); shot(pg, '英文版')
        ok(f'free on drive {V}' in pg.inner_text('#say'), pg.inner_text('#say')); pg.evaluate("call('/api/lang',{Lang:'zh'})")
        pg.evaluate("call('/api/quit',{})"); time.sleep(12)
        ok(b'cbill.exe' not in subprocess.run(['tasklist'], capture_output=True).stdout, '退出了')
        put(r'照片\关着的时候.zip', 900)
        pg = window(p); n = wait(pg, f"S.disks.some(d=>d.v==='{V}'&&d.on)", 30); pg.click(f'#gauge .dk:has-text("{V} 盘")'); n = wait(pg, "S.phase==='run'&&disk!=='C'", 60); pg.wait_for_timeout(1500)
        ok(n is not None and pg.evaluate("S.sheet.rows.some(r=>r.what==='照片'&&r.d>8e8)"), '重新打开，自动接着记，关着时写的 900 MB 也补上了')
        pg.click('#rail >> text=设置'); pg.wait_for_timeout(1500); pg.click('#diskSet >> text=停掉'); pg.wait_for_timeout(500); pg.click('.dlg .btn.kill'); pg.wait_for_timeout(3000)
        ok(pg.evaluate(f"S.disks.some(d=>d.v==='{V}'&&!d.on)") and not [x for x in os.listdir(os.environ['LOCALAPPDATA'] + r'\CBill') if x.startswith('disk')], '停掉以后，它的记录删干净了')
finally:
    subprocess.run(['taskkill', '/f', '/im', 'cbill.exe'], capture_output=True)
    diskpart(f'select vdisk file="{IMG}"', 'detach vdisk'); diskpart(f'select vdisk file="{IMG2}"', 'detach vdisk')
    print(sorted(os.listdir(os.environ['LOCALAPPDATA'] + r'\CBill')))
print('没通过的：', bad or '没有')
sys.exit(bool(bad))
