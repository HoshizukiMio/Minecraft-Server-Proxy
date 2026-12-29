"""Run with python tests/panel.py BINARY [SCREENSHOT_DIR]. Requires Playwright and Chromium."""
import json
import math
import os
from pathlib import Path
import random
import secrets
import socket
import subprocess
import sys
import tempfile
import time
from playwright.sync_api import sync_playwright, expect
from management_e2e import listener, login, HOST, BINARY

shots = Path(sys.argv[2]) if len(sys.argv) > 2 else None
if shots:
    shots.mkdir(exist_ok=True,parents=True)


def sample_data():
    rng = random.Random(20)
    now = int(time.time())
    totals = {name.lower(): dict(upload_bytes=rng.randint(10**7, 10**8), download_bytes=rng.randint(10**8, 10**9))
              for name in ('Aster','Ren','Cobalt','Lantern','Rain','Nova','Mochi','Snow','Kiri','Moss')}
    history = [dict(timestamp=now-86400+i*60,online_users=max(0,int(
        8+5*math.cos(.007*i)+2*math.sin(.016*i)+rng.uniform(-.18,.18)))) for i in range(1440)]
    return dict(version=1,policy=dict(max_users=40,whitelist={},blacklist={},user_proxies={}),
                traffic=totals,history=history)


def test():
    with tempfile.TemporaryDirectory() as tmp, listener() as upstream, listener() as proxy, listener() as admin:
        p, a = proxy.getsockname()[1], admin.getsockname()[1]
        proxy.close()
        admin.close()
        config = dict(Services=[dict(Name='Local', Listen=p)],
                      Router=dict(Rules=[dict(Type='always', Sniff=['minecraft'], Outbound='out')],
                                  DefaultOutbound='RESET'),
                      Outbounds=[dict(Name='out', TargetAddress=HOST, TargetPort=upstream.getsockname()[1],
                                      Minecraft=dict(ManagedDomain='mc.example.org'))])
        Path(tmp,'Minecraft-Server-Proxy.json').write_text(json.dumps(config))
        Path(tmp,'ZBProxy.json').write_text('invalid legacy config')
        data = sample_data()
        data['servers'] = {'test.mc.example.org': dict(name='Local',subdomain='test',address=HOST,
                                                      port=upstream.getsockname()[1],enabled=True)}
        Path(tmp,'Minecraft-Server-Proxy-management.json').write_text(json.dumps(data))
        key = secrets.token_hex(24)
        proc = subprocess.Popen([BINARY], cwd=tmp,env=dict(os.environ,MSP_ADMIN_PASSWORD=key,
                                MSP_ADMIN_LISTEN=f'{HOST}:{a}', MSP_ADMIN_STATE=''))
        sessions = []
        try:
            with sync_playwright() as pw:
                browser = pw.chromium.launch(executable_path=os.getenv('CHROME') or None)
                page = browser.new_page(viewport=dict(width=1440,height=960),color_scheme='light')
                errors=[]
                page.on('pageerror',lambda e:(print(e),errors.append(str(e))))
                page.goto(f'http://{HOST}:{a}')
                def shot(label):
                    if shots:
                        page.screenshot(path=str(shots/(label+'.png')),full_page=True)
                def click(sel):
                    page.locator(sel).first.click(timeout=4000)
                def action(k):
                    click(f'[data-action="{k}"]')
                def wait(sel):
                    page.locator(sel).first.wait_for(timeout=4500)
                def visit(tab):
                    print('visit',tab)
                    click(f'nav a[href="#{tab}"]')
                    try:
                        wait('#content .card')
                    except Exception:
                        print(page.url,page.locator('body').inner_text()[:600])
                        raise
                def save():
                    click('#submit')
                    expect(page.locator('dialog')).not_to_be_visible()
                shot('signin')
                page.fill('#password','wrong')
                click('#signin .primary')
                expect(page.locator('#error')).not_to_be_empty()
                for name in ['Mochi','Aster','Kiri','Cobalt']:
                    s = login(p,name,'test.mc.example.org')
                    r = upstream.accept()[0]
                    r.settimeout(3)
                    assert r.recv(512)
                    r.sendall(b'm'*1024)
                    sessions.extend([r,s])
                page.fill('#password',key)
                click('#signin .primary')
                wait('#chart')
                expect(page.locator('tbody tr')).to_have_count(4)
                shot('overview')
                click('#shell .theme')
                page.wait_for_timeout(2900)
                shot('dark')
                page.set_viewport_size(dict(width=390,height=844))
                shot('mobile')
                for name in ['traffic','access','settings','logs','players','overview','servers']:
                    visit(name)
                    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),name
                action('new-server')
                page.fill('[name=name]','Hypixel')
                page.fill('[name=subdomain]','test')
                page.fill('[name=address]','mc.hypixel.net')
                click('#submit')
                expect(page.locator('#invalid')).not_to_be_empty()
                page.fill('[name=subdomain]','hypixel')
                expect(page.locator('#server-preview')).to_contain_text('hypixel.mc.example.org')
                page.check('[name=srv]')
                save()
                expect(page.locator('.server-entry')).to_have_count(2)
                action('new-server')
                page.select_option('[name=edition]', 'bedrock')
                expect(page.locator('[name=port]')).to_have_value('19132')
                expect(page.locator('[name=listen_port]')).to_have_value('19132')
                expect(page.locator('[name=srv]')).not_to_be_visible()
                page.fill('[name=name]','Bedrock')
                page.fill('[name=subdomain]','pe')
                page.fill('[name=address]','play.example.net')
                expect(page.locator('#server-preview')).to_contain_text('UDP 19132')
                page.uncheck('[name=enabled]')
                save()
                expect(page.locator('.server-entry')).to_have_count(3)
                expect(page.locator('[data-value="pe"]').first).to_be_visible()
                assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
                page.wait_for_timeout(2900)
                shot('servers-mobile')
                page.set_viewport_size(dict(width=1440,height=960))
                shot('servers')
                click('[data-action="edit-server"][data-value="pe"]')
                expect(page.locator('[name=edition]')).to_have_value('bedrock')
                expect(page.locator('[name=listen_port]')).to_have_value('19132')
                click('#back')
                click('[data-action="delete-server"][data-value="pe"]')
                save()
                expect(page.locator('.server-entry')).to_have_count(2)
                action('edit-server')
                page.fill('[name=port]','25566')
                save()
                expect(page.locator('.server-entry').first).to_contain_text('25566')
                action('toggle-server')
                save()
                expect(page.locator('.server-entry .tag').first).to_have_text('已停用')
                page.reload()
                expect(page.locator('.server-entry .tag').first).to_have_text('已停用')
                action('toggle-server')
                save()
                expect(page.locator('.server-entry .tag').first).to_have_text('已启用')
                action('delete-server')
                save()
                expect(page.locator('.server-entry')).to_have_count(1)
                visit('players')
                action('detail')
                click('#submit')
                action('kick')
                save()
                expect(page.locator('#results tr td:first-child')).to_have_count(3)
                action('route')
                page.fill('[name=username]','TestUser')
                page.fill('[name=proxy_address]','example.org')
                save()
                wait('[data-action=unroute]')
                action('unroute')
                save()
                visit('access')
                for k in ['white','black']:
                    action('add_'+k)
                    page.fill('[name=username]','TestName')
                    save()
                    wait('[data-action=remove_'+k+']')
                    action('remove_'+k)
                    save()
                    expect(page.locator('[data-action=remove_'+k+']')).to_have_count(0)
                action('switch')
                save()
                expect(page.locator('[data-action=switch]')).to_have_text('关闭白名单')
                visit('settings')
                action('limit')
                page.fill('[name=max_users]','15')
                save()
                expect(page.locator('#content h1')).to_have_text('15 人')
                action('motd')
                page.fill('textarea','{"description":{"text":"<b>Test</b>"}}')
                save()
                wait('code')
                expect(page.locator('code b')).to_have_count(0)
                action('reset')
                save()
                visit('traffic')
                page.fill('.search','mochi')
                expect(page.locator('#results tbody tr')).to_have_count(1)
                page.reload()
                wait('.search')
                click('#logout')
                wait('#signin')
                assert not errors,errors
                print('PASS browser')
                browser.close()
        finally:
            for s in sessions:
                s.close()
            proc.terminate()
            proc.wait(timeout=6)


if __name__=='__main__':
    test()
