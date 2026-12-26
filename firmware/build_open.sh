set -eu
mkdir -p build
cd upstream/fw
sed 's/0x08007000/0x08058000/g;s/LENGTH = 256K/LENGTH = 160K/' common/link.ld > ../../build/open.ld
sed 's/SCB_VTOR = 0x08007000;/SCB_VTOR = 0x08058000; __asm volatile ("dsb\\n isb" ::: "memory");/' common/board.c > ../../build/board.c
python3 -m ziglang cc -target thumb-freestanding-eabihf -mcpu=cortex_m4+vfp4d16sp -mfpu=fpv4-sp-d16 -mfloat-abi=hard -O2 -g -ffreestanding -fno-stack-protector -fno-builtin -fno-unwind-tables -ffunction-sections -fdata-sections -I../../include -Icommon -Icore -Iapp -Istorage -Ithird_party/fatfs -nostdlib -Wl,-e,Reset_Handler -Wl,--gc-sections -Wl,-T,../../build/open.ld app/*.c $(ls common/*.c|grep -v board.c) ../../build/board.c core/*.c storage/*.c third_party/fatfs/ff.c -o ../../build/open.elf
