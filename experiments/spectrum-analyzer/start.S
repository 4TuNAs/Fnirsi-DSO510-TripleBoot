.syntax unified
.cpu cortex-m4
.thumb
.section .entry,"ax",%progbits
.global _start
.type _start,%function
_start:
    mov r4,sp
    mrs r5,primask
    cpsid i
    ldr r0,=0x20037800
    mov sp,r0
    push {r4,r5,r6,lr}
    bl chooser
    pop {r4,r5,r6,lr}
    mov sp,r4
    msr primask,r5
    bx r0
.ltorg
