from pathlib import Path
import argparse,json,os,socket,struct,subprocess,tempfile,time,signal
p=argparse.ArgumentParser()
p.add_argument('qemu',type=Path)
p.add_argument('release',type=Path)
p.add_argument('focus_asset',type=Path)
a=p.parse_args()
with tempfile.TemporaryDirectory(prefix='zap-wire-') as d:
 d=Path(d); (d/'state').mkdir(); binpath=d/'bin';binpath.mkdir()
 for asset in ['zapfast-echo-arm','keyboard.tar.gz','runtime.tar.gz']: (binpath/asset).symlink_to(a.release.resolve()/asset)
 (binpath/'focus.tar.gz').symlink_to(a.focus_asset.resolve())
 old=d/'state'/'runtime-0.22.2-2';old.mkdir();(old/'.complete').touch(); (old/'cache-sentinel').touch()
 archive=d/'state'/'data'/'archive-fixture';archive.parent.mkdir();archive.write_text('synthetic archive fixture')
 with socket.socket(socket.AF_UNIX,socket.SOCK_STREAM) as s:
  s.bind(str(d/'api.sock'));s.settimeout(35);s.listen(1)
  env={**os.environ,'TECHO5_ADDON_API':str(d/'api.sock'),'TECHO5_ADDON_STATE':str(d/'state'),'TECHO5_ADDON_BIN':str(binpath)}
  p=subprocess.Popen([a.qemu.resolve(),'-cpu','cortex-a15',binpath/'zapfast-echo-arm'],env=env)
  try:
   c,_=s.accept();c.settimeout(4)
   with c:
    f=c.makefile('rb')
    def recv():return json.loads(f.read(struct.unpack('>I',f.read(4))[0]))
    def send(x):
     b=json.dumps(x).encode();c.sendall(struct.pack('>I',len(b))+b)
    def ack(x,res=None):send({'id':x['id'],'ok':True,'result':res or {}})
    x=recv();assert x['op']=='hello' and x['args']=={'api':1},x
    assert (old/'cache-sentinel').exists() and archive.read_text()=='synthetic archive fixture'
    assert (d/'state'/'focus-0.22.2-3'/'at-spi2-registryd').exists()
    assert not (d/'state'/'profile-auto-v1').exists()
    dictionary=d/'state'/'keyboard-0.22.2-5'/'en-GB.txt'
    assert sum(1 for _ in dictionary.open())==83135
    assert (d/'state'/'runtime-0.22.2-6'/'.complete').exists()
    assert (d/'state'/'runtime-0.22.2-6'/'app'/'zapfast').is_file()
    assert (old/'.complete').exists()
    ack(x,{'api':1,'addon':'zapfast-echo','capabilities':['screen','panel'],'device':{'family':'show','board':'cronos','width':960,'height':480}})
    x=recv();assert x['op']=='scene.set' and x['args']['on']=='page',x;ack(x)
    send({'event':'touch','data':{'id':'launch','on':'page'}})
    x=recv();assert x['op']=='panel.take',x;ack(x,{'kind':'fbdev','device':'/dev/fb0','width':480,'height':960,'rotation':90})
    x=recv();assert x['op']=='panel.release',x;ack(x)
    x=recv();assert x['op']=='scene.set',x;ack(x)
    p.send_signal(signal.SIGTERM); assert p.wait(7)==0
    print('Exact ARMv7 release: fresh -6 archive extraction with preserved -2 rollback cache, focus and keyboard asset extraction, preserved legacy state, hello, page, user tap, lease request, no framebuffer fail-closed, panel release, and graceful exit passed.')
  finally:
   if p.poll() is None:p.kill();p.wait()
