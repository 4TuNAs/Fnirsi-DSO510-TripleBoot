"""Rebuild from the exact dual or from this triple image, checking both donor slots."""
from pathlib import Path
import hashlib, os, struct, subprocess as sp, sys, zlib
from elftools.elf.elffile import ELFFile

if not __debug__: sys.exit('Enable Python assertions.')
if len(sys.argv)!=2: sys.exit('python3 build.py donor.bin')
donor=Path(sys.argv[1]).resolve()
os.chdir(Path(__file__).parent)
def sha(b): return hashlib.sha256(b).hexdigest()
raw=bytearray(donor.read_bytes())
assert len(raw)==670632
menu,op,apre=0x49000,0x51000,0x7f000
if struct.unpack_from('<I',raw,0x33c)[0]==0x8050001:
    raw[menu:apre]=b'\xff'*(apre-menu)
    struct.pack_into('<I',raw,0x33c,0x809e14d)
assert sha(raw)=='54e04ba2d4d40dffb0ef2d820971d1c7719b7dfbd89f90be1e61b3897e2b1fee'
stock=raw[:271808]
struct.pack_into('<I',stock,0x33c,0x08007185)
assert sha(stock)=='ae8b83a5428da4aa660ef7033111316c4bdbd8d8bae218538e29b20d8aff4351'
app=raw[apre:]
i=app.index(b'T232BOOT')
assert app[i+20:i+24]==b'IMG1' and struct.unpack_from('<I',app,i+16)[0]==0x08007185
length,crc=struct.unpack_from('<II',app,i+24)
app[i+16:i+20]=b'\xff'*4
app[i+24:i+32]=b'\xff'*8
assert length==len(app) and zlib.crc32(app)==crc
assert sha(app)=='5ddfb7abdeba84c2a5938bf976b2a3b3af0ed6a945f7eec69e571ddd3e65e39e'
print('Stock SHA, APRE SHA and CRC32 OK',hex(crc),flush=True)
sp.run(['bash','build_open.sh'],check=True)
sp.run([sys.executable,'-m','ziglang','cc','-target','thumb-freestanding-eabi','-mcpu=cortex_m4','-Oz','-g','-ffreestanding','-fno-builtin','-nostdlib','-fno-stack-protector','-fno-unwind-tables','-Werror','-Wall','-Wextra','-Wl,-T,map.ld','start.S','main.c','-o','build/menu.elf'],check=True)
with open('build/menu.elf','rb') as f:
    e=ELFFile(f)
    sect=e.get_section_by_name('.text')
    assert e.header.e_entry==0x8050001 and sect.header.sh_addr==0x8050000
    code=sect.data()
    assert all(s.name in ['.text','.bss','.data'] for s in e.iter_sections() if s.header.sh_flags&2 and s.header.sh_size)
with open('build/open.elf','rb') as f:
    e=ELFFile(f)
    sy={s.name:s.entry.st_value for s in e.get_section_by_name('.symtab').iter_symbols()}
    vec,text,data=[e.get_section_by_name(k) for k in ['.isr_vector','.text','.data']]
    assert all(s.name in ['.isr_vector','.text','.bss','.data'] for s in e.iter_sections() if s.header.sh_flags&2 and s.header.sh_size)
    assert vec.header.sh_addr==0x8058000 and text.header.sh_addr==0x8058190
    assert sy['_sidata']==0x8058190+len(text.data())
    assert data.header.sh_addr==0x20000000 and sy['_ebss']<=0x20016000
    assert any(p.header.p_paddr==sy['_sidata'] and p.header.p_vaddr==0x20000000 and p.data()==data.data() for p in e.iter_segments())
    vt=struct.unpack('<100I',vec.data())
    assert vt[0]==0x20018000 and vt[1]==e.header.e_entry
    for j,key in [(1,'Reset_Handler'),(15,'SysTick_Handler'),(33,'DMA1_Channel7_IRQHandler'),(36,'USB_LP_IRQHandler')]:
        assert vt[j]==sy[key] and vt[j]!=sy['Default_Handler']
    assert all(v==0 or (v&1 and 0x8058190<v<sy['_sidata']) for v in vt[1:])
    payload=vec.data()+text.data()+data.data()
notes=b'\nDSO-510 Open Firmware / jRossel0310 / 7fccb303e37f990ffef4888f9dc6dbfa55d68431 + USB remote control + offset calibration fix\n'+Path('upstream/LICENSE').read_bytes()+b'\n'+Path('LICENSE-Zig').read_bytes()+b'\nAPRE-510 v0.49 / zeromem0 / https://github.com/zeromem0/apre-510\n'
notes+=Path('upstream/fw/common/font8x8.h').read_bytes().split(b'#pragma once')[0]
notes+=Path('upstream/fw/third_party/fatfs/ff.c').read_bytes().split(b'*/',1)[0]+b'*/\n'
assert len(code)<=op-menu and len(payload)+len(notes)<=0x28000
assert raw[menu:apre]==b'\xff'*(apre-menu)
img=bytearray(raw)
img[menu:menu+len(code)]=code
img[op:op+len(payload)+len(notes)]=payload+notes
struct.pack_into('<I',img,0x33c,0x8050001)
assert img[apre:]==raw[apre:] and img[:0x33c]==stock[:0x33c] and img[0x340:len(stock)]==stock[0x340:]
assert all(tag not in img[menu:apre].upper() for tag in [b'SPECTRUM', b'SDR++', b'SDR RADIO', b'DSIQ', b'FFT 4096'])
assert set(img[menu+len(code):op])=={255} and set(img[op+len(payload)+len(notes):apre])=={255}
out=Path('DSO510_103_APRE_OPEN.bin')
if out.resolve()==donor: out=Path('build')/out
out.write_bytes(img)
print('Menu',len(code),'Open',len(payload),'Open reset',hex(vt[1]))
print(out,len(img),sha(img))
