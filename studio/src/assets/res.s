.section .rsrc,"dr"
root:
.long 0,0,0,0x20000
.long 3, 0x80000000+(icons-root)
.long 14,0x80000000+(group-root)
icons:
.long 0,0,0,0x10000
.long 1,0x80000000+(iconlang-root)
group:
.long 0,0,0,0x10000
.long 1,0x80000000+(grouplang-root)
iconlang:
.long 0,0,0,0x10000
.long 1033,iconentry-root
grouplang:
.long 0,0,0,0x10000
.long 1033,groupentry-root
iconentry:
.rva root+180
.long endimage-image,0,0
groupentry:
.rva root+160
.long 20,0,0
header:
.short 0,1,1
.byte 128,128,0,0
.short 1,32
.long endimage-image
.short 1
image:
.incbin "assets/icon.png"
endimage:
