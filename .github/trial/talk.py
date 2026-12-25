# 在真 Windows 的真窗口里和 AI 聊一遍。AI 是假的，就在这台机器上，只看我们发了什么、收得对不对。
import base64, json, os, re, subprocess, sys, threading, time, urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from playwright.sync_api import sync_playwright

sys.stdout.reconfigure(encoding='utf-8')
EXE, KEY = r'C:\cbill-try\cbill.exe', 'sk-shi-pao-yong-de'
got, left, bad = [], [], []


class AI(BaseHTTPRequestHandler):
    def log_message(self, *a): pass

    def do_POST(self):
        d = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        got.append((self.headers.get('Authorization'), d))
        if not d.get('stream'):
            n = len(re.findall(r'^\[\d+\]$', d['messages'][-1]['content'], re.M)) or 1
            a = [{'n': i + 1, 'what': f'试跑看到的第 {i + 1} 样', 'can': 'ask', 'then': '看情况', 'tip': '先别动', 'sure': 'high'} for i in range(n)]
            b = json.dumps({'choices': [{'message': {'content': json.dumps(a, ensure_ascii=False)}}]}).encode()
            self.send_response(200); self.send_header('Content-Length', str(len(b))); self.end_headers(); self.wfile.write(b)
            return
        self.send_response(200); self.send_header('Content-Type', 'text/event-stream'); self.end_headers()
        k = sum(m['role'] == 'user' for m in d['messages'])
        try:
            for i in range(60 if '慢慢说' in d['messages'][-1]['content'] else 20):
                self.wfile.write(('data: ' + json.dumps({'choices': [{'delta': {'content': f'第{k}次回答的第{i}句。'}}]}) + '\n\n').encode()); self.wfile.flush(); time.sleep(.1)
            self.wfile.write(b'data: [DONE]\n\n')
        except OSError:
            left.append(k)


threading.Thread(target=ThreadingHTTPServer(('127.0.0.1', 8899), AI).serve_forever, daemon=True).start()


def ok(c, s):
    print(('[通过] ' if c else '[没通过] ') + s, flush=True)
    if not c: bad.append(s)


def shot(pg, name):
    b = base64.b64encode(pg.screenshot(type='jpeg', quality=80)).decode()
    print('<<<' + name); print('\n'.join(b[i:i + 4000] for i in range(0, len(b), 4000))); print('>>>', flush=True)


def window(p):
    subprocess.Popen([EXE], env={**os.environ, 'WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS': '--remote-debugging-port=9333'})
    for _ in range(90):
        time.sleep(2)
        try:
            urllib.request.urlopen('http://127.0.0.1:9333/json/version', timeout=2).read(); break
        except OSError: pass
    else:
        print(subprocess.run(['powershell', '-NoProfile', '-Command', "Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'cbill|webview' } | ForEach-Object { $_.Name + ' ' + $_.CommandLine }; Get-ChildItem C:\\cbill-try, $env:LOCALAPPDATA\\CBill | Format-Table Name, Length; Get-Content -Encoding UTF8 $env:LOCALAPPDATA\\CBill\\*.log, $env:LOCALAPPDATA\\CBill\\*.txt"], capture_output=True).stdout.decode('utf-8', 'replace')[:9000])
    b = p.chromium.connect_over_cdp('http://127.0.0.1:9333')
    for _ in range(60):
        l = [x for x in b.contexts[0].pages if x.url.startswith('http://127.0.0.1')]
        if l: break
        time.sleep(1)
    l[0].on('pageerror', lambda e: ok(False, f'页面报错：{e}'))
    l[0].wait_for_function("typeof S!=='undefined'&&S&&S.phase==='run'", timeout=300000)
    return b, l[0]


def folder(pg):
    pg.evaluate("F.open('C:\\\\ProgramData').then(()=>go('files'))"); pg.wait_for_timeout(3000)
    pg.click('#fileList .row >> nth=0', position={'x': 60, 'y': 20}); pg.wait_for_timeout(500)


try:
    with sync_playwright() as p:
        b, pg = window(p)
        print('浏览器内核', b.version)
        pg.evaluate("call('/api/met',{}).then(()=>location.reload())"); pg.wait_for_timeout(6000)
        pg.evaluate("k=>call('/api/ai/save',{URL:'http://127.0.0.1:8899/v1',Key:k,Model:'m'}).then(()=>AI.load())", KEY); pg.wait_for_timeout(1500)
        folder(pg); shot(pg, '选中一样')
        pg.click('#fileSide >> text=问 AI'); pg.wait_for_timeout(1000); pg.click('.dlg .btn.main')
        pg.wait_for_selector('#talk', state='visible', timeout=20000); pg.wait_for_timeout(1500)
        ok('试跑看到的第 1 样' in pg.inner_text('#talk'), '问完自动打开对话，能看到第一次的判断')
        ok(pg.evaluate("document.activeElement.tagName") == 'TEXTAREA', '光标在输入框里')
        ok(got[0][0] == 'Bearer ' + KEY, '密钥原样发到了')
        pg.keyboard.type('删了会丢东西吗'); pg.keyboard.press('Enter'); pg.wait_for_timeout(900)
        a = len(pg.inner_text('#talk')); pg.wait_for_timeout(600); c = len(pg.inner_text('#talk'))
        ok('第2次回答' in pg.inner_text('#talk') and c > a, f'边想边出字：{a} 字，0.6 秒后 {c} 字'); pg.wait_for_timeout(2500)
        pg.keyboard.type('那为什么这么大'); pg.keyboard.press('Enter'); pg.wait_for_timeout(4000)
        r = [m['role'] for m in got[-1][1]['messages']]
        ok(r == ['system'] + ['user', 'assistant'] * 2 + ['user'], '第二次追问带上了前面全部对话：' + ' '.join(r))
        ok('第2次回答的第19句' in got[-1][1]['messages'][4]['content'], '前一句回答一字不少地带上了')
        shot(pg, '追问两次')
        pg.keyboard.type('慢慢说'); pg.keyboard.press('Enter'); pg.wait_for_timeout(1500); pg.click('#talkGo'); pg.wait_for_timeout(1500)
        ok('说到这里停了' in pg.inner_text('#talk'), '按停就停'); ok(len(left) == 1, '停了以后 AI 那边也断开了')
        me = os.environ['USERNAME'].lower()
        ok(all('\\users\\' + me not in json.dumps(d, ensure_ascii=False).lower().replace('\\\\', '\\') for _, d in got), '发出去的没有用户名')
        pg.click('#rail >> text=总览'); pg.wait_for_timeout(1500); pg.click('text=问 AI 该先清什么'); pg.wait_for_timeout(800)
        pg.fill('#talk textarea', '我该先清什么'); pg.keyboard.press('Enter'); pg.wait_for_timeout(1000)
        if pg.is_visible('.dlg .btn.main'): pg.click('.dlg .btn.main')
        pg.wait_for_timeout(4000); ok('第19句' in pg.inner_text('#talk'), '问整个 C 盘'); shot(pg, '问整个C盘')
        print('发出去的整盘情况：\n' + got[-1][1]['messages'][1]['content'])
        subprocess.run(['taskkill', '/f', '/im', 'cbill.exe'], capture_output=True); time.sleep(6)
        b, pg = window(p); folder(pg); pg.click('#fileSide >> text=接着问'); pg.wait_for_timeout(1500)
        t = pg.inner_text('#talk'); ok('那为什么这么大' in t and '说到这里停了' in t, '程序关掉重开，对话还在')
        pg.fill('#talk textarea', '还记得吗'); pg.keyboard.press('Enter'); pg.wait_for_timeout(4000)
        ok(got[-1][0] == 'Bearer ' + KEY and len(got[-1][1]['messages']) >= 9, f"重开后接着问，密钥还在，带了 {len(got[-1][1]['messages'])} 段"); shot(pg, '重开以后')
finally:
    subprocess.run(['taskkill', '/f', '/im', 'cbill.exe'], capture_output=True)
print('没通过的：', bad or '没有')
sys.exit(bool(bad))
