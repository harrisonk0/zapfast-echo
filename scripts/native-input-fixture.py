import gi,json,os,sys
from pathlib import Path
os.environ['NO_AT_BRIDGE']='1'
gi.require_version('Gtk','3.0')
from gi.repository import Gtk,Gdk,Gio,GLib
out=Path(sys.argv[1]);events=0;protected_reads=0
css=b'''window {background:#13191e;color:#eef4f6} label {color:#aac0c5;font:15px Sans} entry {background:#223039;color:#f0f6f6;font:19px Sans;min-height:33px}'''
p=Gtk.CssProvider();p.load_from_data(css);Gtk.StyleContext.add_provider_for_screen(Gdk.Screen.get_default(),p,800)
w=Gtk.Window(title='Offline ZapFast typing fixture');w.set_wmclass('zapfast','zapfast');w.set_default_size(960,442);w.set_decorated(False)
f=Gtk.Fixed();w.add(f)
msg=Gtk.Entry();pw=Gtk.Entry();pw.set_visibility(False);pw.set_input_purpose(Gtk.InputPurpose.PASSWORD)
head=Gtk.Label(label='Offline input test (synthetic text only)');f.put(head,24,8)
for widget,label,y in [(msg,'Message field',55),(pw,'Password fixture',122)]:
  l=Gtk.Label(label=label);f.put(l,24,y-17);widget.set_size_request(880,39);f.put(widget,24,y)
anchor=Gtk.Button(label='Unfocused');anchor.set_size_request(125,30);f.put(anchor,790,4)

def snapshot(*_):
  tmp=out.with_suffix('.tmp');tmp.write_text(json.dumps({'message':msg.get_text(),'password':pw.get_text(),'count':events,'protectedReads':protected_reads}));tmp.replace(out)

def clicked(*_):
  global events
  events+=1;snapshot()

for e in (msg,pw):
 e.connect('changed',snapshot);e.connect('button-press-event',clicked)
# Test the same private AT-SPI D-Bus contract as the release, using
# deterministic adapters around real GTK input widgets. No account is loaded.
xml="""<node>
  <interface name='org.a11y.atspi.Accessible'>
    <method name='GetRole'><arg type='u' direction='out'/></method>
    <method name='GetState'><arg type='au' direction='out'/></method>
  </interface>
  <interface name='org.a11y.atspi.Text'>
    <method name='GetNSelections'><arg type='i' direction='out'/></method>
    <property name='CaretOffset' type='i' access='read'/>
    <property name='CharacterCount' type='i' access='read'/>
  </interface>
</node>"""
bus=Gio.DBusConnection.new_for_address_sync(os.environ['AT_SPI_BUS_ADDRESS'],Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT|Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION,None,None)
info=Gio.DBusNodeInfo.new_for_xml(xml)
entries={}; by_widget={}; last=None
for entry,role,suffix in [(msg,79,'msg'),(pw,40,'pw'),(anchor,43,'button')]:
 path='/org/a11y/atspi/accessible/'+suffix;entries[path]=(entry,role);by_widget[entry]=path

def method(_conn,_sender,path,_iface,name,_args,req):
 global protected_reads
 field,role=entries[path]
 if name=='GetRole':req.return_value(GLib.Variant('(u)', (role,)))
 elif name=='GetState':req.return_value(GLib.Variant('(au)', ([(1<<7 if role in (40,79) else 0)|(1<<12 if w.get_focus()==field else 0),0],)))
 elif name=='GetNSelections':
  if field==pw:
   protected_reads+=1;snapshot();raise RuntimeError('controller requested protected field selections')
  req.return_value(GLib.Variant('(i)', (1 if field.get_selection_bounds() else 0,)))

def prop(_conn,_sender,path,_iface,name):
 global protected_reads
 field,role=entries[path]
 if field==pw:
  protected_reads+=1;snapshot();raise RuntimeError('controller requested protected field metadata')
 return GLib.Variant('i',field.get_position() if name=='CaretOffset' else len(field.get_text()))

for path in entries:
 for iface in info.interfaces:bus.register_object(path,iface,method,prop,None)

def focus_changed(_w,field):
 global last
 path=by_widget.get(field)
 if path==last:return
 for node,gain in [(last,0),(path,1)]:
  if node:bus.emit_signal(None,node,'org.a11y.atspi.Event.Object','StateChanged',GLib.Variant('(siiva{sv})',('focused',gain,0,GLib.Variant('i',0),{})))
 last=path

w.connect_after('set-focus',focus_changed)
w.show_all();anchor.grab_focus();snapshot();Gtk.main()
