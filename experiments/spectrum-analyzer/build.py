from pathlib import Path
import subprocess as sp,sys,struct,hashlib,os
from elftools.elf.elffile import ELFFile
def sha(data): return hashlib.sha256(data).hexdigest()
original=Path(sys.argv[1]).resolve().read_bytes()
if sha(original)!='54e04ba2d4d40dffb0ef2d820971d1c7719b7dfbd89f90be1e61b3897e2b1fee':sys.exit('Wrong input. Use the exact V1.0.3 + APRE v0.49 dual image.')
os.chdir(Path(__file__).parent)
sp.run([sys.executable,'-m','ziglang','cc','-target','thumb-freestanding-eabi','-mcpu=cortex_m4','-Oz','-g','-ffreestanding','-fno-builtin','-nostdlib','-fno-stack-protector','-fno-unwind-tables','-Werror','-Wall','-Wextra','-Wl,-T,map.ld','start.S','main.c','-o','triple.elf'],check=True)
with open('triple.elf','rb') as f:
 e=ELFFile(f)
 sect=e.get_section_by_name('.text')
 assert e.header.e_entry==0x8050001 and sect.header.sh_addr==0x8050000
 code=sect.data()
 print('ROM:',len(code),'BSS:',e.get_section_by_name('.bss').header.sh_size)
 assert all(s.name in ['.text','.bss','.data'] for s in e.iter_sections() if s.header.sh_flags&2 and s.header.sh_size)
img=bytearray(original)
offset=0x8050000-0x8007000
assert len(img)==670632 and original[offset:offset+len(code)]==b'\xff'*len(code)
assert struct.unpack_from('<I',original,0x33c)[0]==0x809e14d
img[offset:offset+len(code)]=code
struct.pack_into('<I',img,0x33c,0x8050001)
assert img[0x7f000:]==original[0x7f000:]
out=Path('APP_DSO-510_103_APRE049_FFT.bin')
out.write_bytes(img)
print(out,len(img),sha(img))
