ENTRY(_start)
MEMORY {
 ROM (rx) : ORIGIN = 0x08050000, LENGTH = 216K
 RAM (rw) : ORIGIN = 0x20000000, LENGTH = 208K
}
SECTIONS {
 .text : { KEEP(*(.entry)) *(.text*) *(.rodata*) . = ALIGN(4); } >ROM
 .data : { *(.data*) } >RAM
 .bss (NOLOAD) : { . = ALIGN(4); __begin = .; *(.bss*) *(COMMON) . = ALIGN(4); __end = .; } >RAM
 /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.comment*) }
}
ASSERT(SIZEOF(.data)==0,"No initialized RAM allowed")
