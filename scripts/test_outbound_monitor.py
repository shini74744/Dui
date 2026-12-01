"""Runs inside test-route-health-integration.py's disposable loopback panel."""
import copy
import http.server
import json
import os
from pathlib import Path
import subprocess
import threading
import time
import urllib.parse


def exercise(template, request, opener, base, root, port):
    seen = []
    broken = threading.Event()
    failed_sources = set()
    lock = threading.Lock()

    class Target(http.server.BaseHTTPRequestHandler):
        def do_HEAD(self):
            with lock:
                seen.append((self.client_address[0], self.path))
                fail_route = self.path == '/routed' and self.client_address[0] in failed_sources
            if fail_route or (broken.is_set() and self.path == '/list'):
                self.close_connection = True
                return
            self.send_response(204)
            self.end_headers()

        def do_GET(self):
            if self.path != '/source':
                self.do_HEAD()
                return
            self.send_response(200)
            self.end_headers()
            self.wfile.write(self.client_address[0].encode())


        def log_message(self, *_):
            pass

    server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Target)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    url = 'http://127.0.0.1:' + str(server.server_port)
    cfg = copy.deepcopy(template)
    socks_port = port()
    cfg['inbounds'].append({'tag':'test-client','protocol':'socks','listen':'127.0.0.1','port':socks_port,'settings':{'auth':'noauth'}})
    cfg['routing']['rules'].append({'type':'field','inboundTag':['test-client'],'outboundTag':'direct'})
    ping = {'interval':'10s','timeout':'1s','sampling':1,'destination':url+'/list','connectivity':''}
    cfg['duiDisabledProbes'] = {'outbound':{'pingConfig':ping, 'keep':'user setting'}}
    for tag, source in [('idle','127.0.0.2'),('shared','127.0.0.3')]:
        cfg['outbounds'].append({'tag':tag,'protocol':'freedom','sendThrough':source})
    cfg['outbounds'].append({'tag':'drop','protocol':'blackhole'})
    common = {'subjectSelector':['shared'],'pingConfig':dict(ping,destination=url+'/routed')}
    cfg['strategyObservatory'] = {'roundRobin':common}
    cfg['routing']['balancers'] = [{'tag':'rotation','selector':['shared'],'strategy':{'type':'roundRobin'}}]

    def save(c):
        res = request('/dui/xray/update', {'xraySetting':json.dumps(c)})
        assert res['success'], res.get('msg')
        return json.loads((root/'bin/config.json').read_text())

    def history(tag):
        query = urllib.parse.urlencode({'strategy':'all','outbound':tag,'page':1})
        with opener.open(base+'/dui/xray/probeHistory?'+query,timeout=8) as response:
            res=json.load(response)
        assert res['success'], res.get('msg')
        return res['obj']

    def wait_status(tag, status, after=0):
        end=time.monotonic()+55
        while time.monotonic()<end:
            h=history(tag)
            if any(r['status']==status and r['time']>=after for r in h['rows']):
                return h
            time.sleep(.5)
        raise AssertionError((tag,status,h['state'],h['activeStrategies'],[(r['status'],r['time']) for r in h['rows'][:4]]))

    try:
        runtime=save(cfg)
        assert runtime['duiOutboundMonitor']['subjectSelector']==['direct','idle']
        assert runtime['duiOutboundMonitor']['pingConfig']==ping
        assert 'outbound' not in runtime['strategyObservatory']
        if os.environ.get('DUI_TEST_MONITOR_LEGACY'):
            assert wait_status('shared','success')['activeStrategies']==['roundRobin']
            h=history('idle')
            assert h['autoProbeNeedsUpgrade'] and not h['rows'] and not h['activeStrategies']
            assert not history('drop').get('autoProbeNeedsUpgrade',False)
            print('PASS previous core preserves routing probes and accurately reports upgrade for unprobed outbounds',flush=True)
            return
        h=wait_status('idle','success')
        assert h['activeStrategies']==['autoOutbound'] and not h.get('autoProbeNeedsUpgrade',False)
        assert all(r['strategy']=='autoOutbound' for r in h['rows'])
        assert wait_status('shared','success')['activeStrategies']==['roundRobin']
        assert not history('drop')['rows'] and not history('api')['activeStrategies']
        with lock:
            assert ('127.0.0.2','/list') in seen and ('127.0.0.3','/routed') in seen
            assert ('127.0.0.3','/list') not in seen
        if os.environ.get('DUI_AUTO_BROWSER'):
            cookies=[{'name':c.name,'value':c.value,'url':base+'/'} for h in opener.handlers if hasattr(h,'cookiejar') for c in h.cookiejar]
            subprocess.run(['node',str(Path(__file__).with_name('test-outbound-monitor-ui.cjs'))],
                           env=dict(os.environ,DUI_FIXTURE_BASE=base,DUI_FIXTURE_COOKIES=json.dumps(cookies)),check=True,timeout=120)
        broken.set()
        wait_status('direct','failed',int(time.time()*1000))
        # A failed passive probe must not block a new connection on an existing route.
        answer=subprocess.check_output(['curl','-sS','-m','5','--noproxy','','--socks5-hostname','127.0.0.1:'+str(socks_port),'-o','/dev/null','-w','%{http_code}',url+'/business'])
        assert answer==b'204'
        recovered=int(time.time()*1000)
        broken.clear()
        wait_status('direct','success',recovered)

        # Enable an existing guarded route beside the unguarded list monitor.
        cfg['strategyObservatory']['outbound']=copy.deepcopy(common)
        cfg['routing']['rules'].append({'type':'field','inboundTag':['guarded'],'outboundTag':'shared'})
        cfg['outbounds'][2]['tag']='renamed'
        runtime=save(cfg)
        assert runtime['duiOutboundMonitor']['subjectSelector']==['direct','renamed']
        assert history('idle')['rows'] and not history('idle')['activeStrategies']
        assert wait_status('renamed','success')['activeStrategies']==['autoOutbound']
        assert history('shared')['activeStrategies']==['outbound','roundRobin']
        cfg['outbounds']=[o for o in cfg['outbounds'] if o['tag']!='renamed']
        cfg['outbounds'].reverse()
        runtime=save(cfg)
        assert runtime['duiOutboundMonitor']['subjectSelector']==['direct']
        h=history('renamed')
        assert h['rows'] and not h['activeStrategies']
        stopped=h['total']
        time.sleep(12)
        assert history('renamed')['total']==stopped
        # A separate history-only worker must never be injected into a guarded route.
        cfg['outbounds'].append({'tag':'monitor-only','protocol':'freedom','sendThrough':'127.0.0.4'})
        cfg['strategyObservatory']['outbound']['subjectSelector']=['shared','direct']
        primary=next(r for r in cfg['routing']['rules'] if r.get('inboundTag')==['test-client'])
        primary.update(outboundTag='shared',fallbackTag='direct')
        runtime=save(cfg)
        assert runtime['duiOutboundMonitor']['subjectSelector']==['monitor-only']
        def new_connection():
            res=subprocess.run(['curl','-fsS','-m','3','--noproxy','','--socks5-hostname','127.0.0.1:'+str(socks_port),url+'/source'],capture_output=True)
            return res.stdout.decode() if res.returncode==0 else ''
        def wait_egress(wanted):
            end=time.monotonic()+45
            while time.monotonic()<end:
                if new_connection()==wanted:return
                time.sleep(.3)
            raise AssertionError(('egress',wanted))
        wait_egress('127.0.0.3')
        with lock: failed_sources.add('127.0.0.3')
        wait_egress('127.0.0.1')
        with lock: failed_sources.add('127.0.0.1')
        wait_status('direct','failed',int(time.time()*1000))
        assert new_connection()==''
        with lock: failed_sources.remove('127.0.0.3')
        wait_egress('127.0.0.3')
        print('PASS real SOCKS connections through primary, backup, rejection and return to primary with live monitor',flush=True)
        print('PASS automatic history without traffic, scope reuse, failed probe and normal SOCKS traffic, recovery, rename, reorder, deletion and retention',flush=True)
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
        save(template)
