from unicorn import *
from unicorn.arm_const import *
from elftools.elf.elffile import ELFFile
import struct,math,sys
from pathlib import Path
src=Path('DSO510_103_APRE_OPEN.bin').read_bytes()
with open('build/menu.elf','rb') as f:
 elf=ELFFile(f)
 symbols={s.name:s.entry.st_value for s in elf.get_section_by_name('.symtab').iter_symbols()}
 sizes={s.name:s.entry.st_size for s in elf.get_section_by_name('.symtab').iter_symbols()}
 t=elf.get_section_by_name('.text').data()
 assert t==src[0x49000:0x49000+len(t)]
def device():
 u=Uc(UC_ARCH_ARM, UC_MODE_THUMB|UC_MODE_MCLASS)
 u.ctl_set_cpu_model(UC_CPU_ARM_CORTEX_M4)
 for a,n in [(0x8000000,0x100000),(0x20000000,0x38000),(0x40000000,0x30000),(0xe0000000,0x10000),(0x6001f000,0x2000),(0xa0000000,4096)]:
  u.mem_map(a,n)
 u.mem_write(0x8007000,src)
 u.mem_protect(0x8000000,0x100000,UC_PROT_READ|UC_PROT_EXEC)
 u.reg_write(UC_ARM_REG_SP,0x20037000)
 return u
def wr(u,p,v):
 n=sizes[p] if isinstance(p,str) else 4
 u.mem_write(symbols.get(p,p),int(v).to_bytes(n,'little'))
def rd(u,p):
 n=sizes[p] if isinstance(p,str) else 4
 return int.from_bytes(u.mem_read(symbols.get(p,p),n),'little',signed=True)
def run(u,name):
 u.reg_write(UC_ARM_REG_LR,0x80e0001)
 u.emu_start(symbols[name],0x80e0000,count=10000000)
 assert u.reg_read(UC_ARM_REG_PC)==0x80e0000
def save(u,name):
 if '--preview' not in sys.argv:return
 from PIL import Image
 colors=struct.unpack('<10H',u.mem_read(symbols['pal'],20))
 im=Image.new('RGB',(320,240))
 im.putdata([((colors[c]>>11)*255//31,((colors[c]>>5)&63)*255//63,(colors[c]&31)*255//31) for c in u.mem_read(symbols['fb'],76800)])
 im.save(name+'.png')

with open('build/open.elf','rb') as f:
 elf=ELFFile(f)
 sy={s.name:s.entry.st_value for s in elf.get_section_by_name('.symtab').iter_symbols()}
 payload=b''.join(elf.get_section_by_name(k).data() for k in ['.isr_vector','.text','.data'])
 assert src[0x51000:0x51000+len(payload)]==payload
OPEN=sy['keys_init']&~1
def boot(name,seq,target):
 u=device();events=list(seq);visited=[];imgs=[];status=[]
 def k(u,a,n,d):
  if not events:
   raise RuntimeError('No keys left in '+name)
  key=events.pop(0)
  u.reg_write(UC_ARM_REG_R0,key);u.reg_write(UC_ARM_REG_PC,u.reg_read(UC_ARM_REG_LR))
 def frame(u,a,n,d):
  imgs.append(a);save(u,name+str(len(imgs)))
  u.reg_write(UC_ARM_REG_PC,u.reg_read(UC_ARM_REG_LR))
 def hook(u,s,cb):
  a=symbols[s]&~1;u.hook_add(UC_HOOK_CODE,cb,begin=a,end=a)
 hook(u,'keys',k);hook(u,'show',frame)
 def clock(u,access,a,size,value,d):
  v=rd(u,a)&0xffffffff
  if a==0x40021000:v|=2|((v&0x1010000)<<1)
  if a==0x40021004:v=(v&~12)|((v&3)<<2)

  wr(u,a,v)
 for a in [0x40021000,0x40021004]:
  u.hook_add(UC_HOOK_MEM_READ,clock,begin=a,end=a)
 def done(u,a,n,d):visited.append(a);u.emu_stop()
 u.hook_add(UC_HOOK_CODE,done,begin=target,end=target)
 if target==OPEN:
  u.mem_write(0x20000000,bytes([0xa5])*0x18000)
  def at_reset(u,a,n,d):
   assert u.reg_read(UC_ARM_REG_SP)==0x20018000 and u.reg_read(UC_ARM_REG_PRIMASK)==1
   assert rd(u,0xe000ed08)==0x8058000
   status.append('reset')
  def at_main(u,a,n,d):
   assert u.mem_read(sy['_sdata'],sy['_edata']-sy['_sdata'])==u.mem_read(sy['_sidata'],sy['_edata']-sy['_sdata'])
   assert not any(u.mem_read(sy['_sbss'],sy['_ebss']-sy['_sbss']))
   assert rd(u,0xe000ed88)&0xf00000==0xf00000
   status.append('ram')
  for key,fn in [('Reset_Handler',at_reset),('main',at_main)]:
   addr=sy[key]&~1
   u.hook_add(UC_HOOK_CODE,fn,begin=addr,end=addr)
 try:u.emu_start(struct.unpack_from('<I',src,0x33c)[0],0,count=36000000)
 except Exception as e:print(name,hex(u.reg_read(UC_ARM_REG_PC)),e);raise
 assert visited,(name,hex(u.reg_read(UC_ARM_REG_PC)),len(imgs))

 if target==OPEN:
  assert status==['reset','ram'] and rd(u,0xe000ed08)==0x8058000
  assert rd(u,0xe000e014)==239999 and rd(u,0xe000e010)==7
  assert u.reg_read(UC_ARM_REG_PRIMASK)==0 and rd(u,sy['SystemCoreClock'])==240000000
 if target==0x8007184:assert u.reg_read(UC_ARM_REG_SP)==0x20037000 and u.reg_read(UC_ARM_REG_PRIMASK)==0
 assert not events
 print(name,'passed',hex(visited[0]),len(imgs),'frames')
boot('factory',[1],0x8007184)
boot('apre',[64],0x809f91c)
boot('menu1',[0,16,0],0x8007184)
boot('menu2',[0,2,0,16,0],0x809f91c)
boot('menu3',[0,1,0,16,0,0],OPEN)
boot('mode',[32,32,0],OPEN)
boot('wheel',[0,8,0,8,0,64,0,0],OPEN)
def io_test():
 u=device()
 pins=[(0x40011008,7),(0x40011008,8),(0x40010c08,13),(0x40010c08,15),(0x40010c08,14),(0x40011008,6),(0x40011008,9),(0x40011408,13),(0x40011408,2)]
 for bit,(port,pin) in enumerate(pins):
  for addr,_ in pins:wr(u,addr,65535)
  wr(u,port,65535^(1<<pin));run(u,'keys')
  assert u.reg_read(UC_ARM_REG_R0)==1<<bit
 seq=[]
 def write(u,access,a,size,v,d):
  assert size==2
  seq.append((a,v))
 u.hook_add(UC_HOOK_MEM_WRITE,write,begin=0x6001fffe,end=0x60020001)
 u.mem_write(symbols['fb'],bytes(range(10))*7680)
 run(u,'show')
 assert len(seq)==76811
 assert [v for a,v in seq[:11]]==[42,0,0,1,63,43,0,0,0,239,44]
 pal=list(struct.unpack('<10H',u.mem_read(symbols['pal'],20)))
 assert [v for a,v in seq[11:] if a==0x60020000]==pal*7680
 print('9 active-low buttons and 76800 pixel transaction passed')
io_test()
