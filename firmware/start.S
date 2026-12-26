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
    ldr r1,=0x08058000
    cmp r0,r1
    beq open_reset
    mov sp,r4
    msr primask,r5
    bx r0
open_reset:
    ldr r1,=0xe000ed08
    str r0,[r1]
    dsb
    isb
    ldr r1,[r0]
    ldr r2,[r0,#4]
    movs r3,#0
    msr control,r3
    msr basepri,r3
    isb
    msr msp,r1
    bx r2
.ltorg
